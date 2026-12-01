package mqtt

import (
	"fmt"
	"os"
	"testing"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"github.com/stretchr/testify/require"
)

func TestMessageValidation(t *testing.T) {
	client := &Client{}
	require.ErrorContains(t, client.Publish("topic", 3, false, nil), "QoS")
	require.ErrorContains(t, client.Subscribe("", 0, nil), "topic")
}

func TestSubscriptionsSurviveReconnect(t *testing.T) {
	url := os.Getenv("MQTT_TEST_URL")
	if url == "" {
		t.Skip("set MQTT_TEST_URL to a disposable MQTT broker")
	}
	id := fmt.Sprintf("reconnect-%d", time.Now().UnixNano())
	client, err := Open(Options{URL: url, ClientID: id, ConnectTimeout: 3 * time.Second, KeepAlive: 5 * time.Second})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	received := make(chan string, 4)
	topic := "test/" + id
	require.NoError(t, client.Subscribe(topic, 1, func(_ paho.Client, m paho.Message) {
		received <- string(m.Payload())
	}))
	checkDelivery := func(payload string) {
		t.Helper()
		require.NoError(t, client.Publish(topic, 1, false, []byte(payload)))
		select {
		case got := <-received:
			require.Equal(t, payload, got)
		case <-time.After(3 * time.Second):
			t.Fatal("message not received: " + payload)
		}
	}
	checkDelivery("before reconnect")

	// A clean session with the same ID drops the original connection and its subscriptions.
	displaced := make(chan struct{})
	other := paho.NewClient(paho.NewClientOptions().AddBroker(url).SetClientID(id).
		SetAutoReconnect(false).SetConnectionLostHandler(func(paho.Client, error) { close(displaced) }))
	token := other.Connect()
	require.True(t, token.WaitTimeout(3*time.Second))
	require.NoError(t, token.Error())
	t.Cleanup(func() { other.Disconnect(0) })
	select {
	case <-displaced:
	case <-time.After(10 * time.Second):
		t.Fatal("original client did not reconnect")
	}
	require.Eventually(t, func() bool { return client.Ping(t.Context()) == nil }, 3*time.Second, 10*time.Millisecond)
	checkDelivery("after reconnect")
}
