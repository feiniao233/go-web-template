package mqtt

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"github.com/sirupsen/logrus"
)

var (
	ErrDisconnected         = errors.New("mqtt is disconnected")
	ErrSubscriptionsPending = errors.New("mqtt subscriptions are not ready")
)

type Options struct {
	URL            string
	ClientID       string
	Username       string
	Password       string
	ConnectTimeout time.Duration
	KeepAlive      time.Duration
	Logger         *logrus.Logger
}

type subscription struct {
	qos     byte
	handler paho.MessageHandler
	active  bool
}

type Client struct {
	client        paho.Client
	timeout       time.Duration
	logger        *logrus.Logger
	mu            sync.Mutex
	subscriptions map[string]*subscription
	pending       atomic.Bool
}

func Open(options Options) (*Client, error) {
	if options.URL == "" {
		return &Client{}, nil
	}
	c := &Client{timeout: options.ConnectTimeout, logger: options.Logger, subscriptions: make(map[string]*subscription)}
	clientOptions := paho.NewClientOptions().
		AddBroker(options.URL).
		SetClientID(options.ClientID).
		SetUsername(options.Username).
		SetPassword(options.Password).
		SetConnectTimeout(options.ConnectTimeout).
		SetKeepAlive(options.KeepAlive).
		SetAutoReconnect(true).
		SetReconnectingHandler(func(paho.Client, *paho.ClientOptions) { c.markSubscriptionsPending() }).
		SetOnConnectHandler(c.onConnect)
	if options.Logger != nil {
		clientOptions.SetConnectionLostHandler(func(_ paho.Client, err error) {
			options.Logger.WithError(err).Warn("mqtt connection lost")
		})
	}
	c.client = paho.NewClient(clientOptions)
	token := c.client.Connect()
	if !token.WaitTimeout(options.ConnectTimeout) {
		c.client.Disconnect(0)
		return nil, fmt.Errorf("connect MQTT: timeout after %s", options.ConnectTimeout)
	}
	if err := token.Error(); err != nil {
		return nil, fmt.Errorf("connect MQTT: %w", err)
	}
	return c, nil
}

func (c *Client) Enabled() bool { return c != nil && c.client != nil }

func (c *Client) Ping(context.Context) error {
	if !c.Enabled() || !c.client.IsConnectionOpen() {
		return ErrDisconnected
	}
	if c.pending.Load() {
		return ErrSubscriptionsPending
	}
	return nil
}

func (c *Client) Publish(topic string, qos byte, retained bool, payload []byte) error {
	if qos > 2 {
		return fmt.Errorf("invalid MQTT QoS %d", qos)
	}
	if topic == "" {
		return fmt.Errorf("MQTT topic is required")
	}
	if !c.Enabled() {
		return ErrDisconnected
	}
	token := c.client.Publish(topic, qos, retained, payload)
	if !token.WaitTimeout(c.timeout) {
		return fmt.Errorf("publish MQTT message: timeout after %s", c.timeout)
	}
	return token.Error()
}

func (c *Client) Subscribe(topic string, qos byte, handler paho.MessageHandler) error {
	if qos > 2 {
		return fmt.Errorf("invalid MQTT QoS %d", qos)
	}
	if topic == "" || handler == nil {
		return fmt.Errorf("MQTT topic and handler are required")
	}
	if !c.Enabled() {
		return ErrDisconnected
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.subscribe(topic, qos, handler); err != nil {
		return err
	}
	c.subscriptions[topic] = &subscription{qos: qos, handler: handler, active: true}
	c.updatePending()
	return nil
}

func (c *Client) subscribe(topic string, qos byte, handler paho.MessageHandler) error {
	token := c.client.Subscribe(topic, qos, handler)
	if !token.WaitTimeout(c.timeout) {
		return fmt.Errorf("subscribe MQTT topic %s: timeout after %s", topic, c.timeout)
	}
	if err := token.Error(); err != nil {
		return err
	}
	// Paho exposes a broker refusal (SUBACK 0x80) via Result, not Token.Error.
	for _, granted := range token.(*paho.SubscribeToken).Result() {
		if granted <= 2 {
			return nil
		}
	}
	return fmt.Errorf("MQTT subscription to %s was not acknowledged", topic)
}

func (c *Client) markSubscriptionsPending() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, sub := range c.subscriptions {
		sub.active = false
	}
	c.pending.Store(len(c.subscriptions) != 0)
}

func (c *Client) updatePending() {
	for _, sub := range c.subscriptions {
		if !sub.active {
			c.pending.Store(true)
			return
		}
	}
	c.pending.Store(false)
}

func (c *Client) onConnect(_ paho.Client) {
	if c.logger != nil {
		c.logger.Info("mqtt connected")
	}
	for attempt := range 3 {
		if !c.pending.Load() || !c.client.IsConnectionOpen() {
			return
		}
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 250 * time.Millisecond)
		}
		c.restoreSubscriptions()
	}
}

func (c *Client) restoreSubscriptions() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for topic, sub := range c.subscriptions {
		if !c.client.IsConnectionOpen() {
			return
		}
		if sub.active {
			continue
		}
		err := c.subscribe(topic, sub.qos, sub.handler)
		sub.active = err == nil
		if err != nil && c.logger != nil {
			c.logger.WithError(err).WithField("topic", topic).Warn("restore MQTT subscription")
		}
	}
	c.updatePending()
}

func (c *Client) Close() error {
	if c.Enabled() {
		c.client.Disconnect(250)
	}
	return nil
}
