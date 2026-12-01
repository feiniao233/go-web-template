package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

//go:embed readme.md.tmpl
var readmeSource string

type readmeData struct {
	Name           string
	Database       string
	DatabaseName   string
	Telemetry      string
	TelemetryName  string
	Redis          bool
	MQTT           bool
	RedisStream    bool
	EmbedFrontend  bool
	UISDKFrontend  bool
	Components     []string
	Services       []string
	ConfigSections []string
}

func adaptReadme(root string, opts options) error {
	data := readmeData{
		Name: opts.name, Database: opts.database, Telemetry: opts.telemetry,
		Redis: opts.redis, MQTT: opts.mqtt, RedisStream: opts.redisStream,
		EmbedFrontend:  opts.frontend == "embed",
		UISDKFrontend:  opts.frontend == "ui-sdk",
		Components:     []string{"gin"},
		ConfigSections: []string{"http"},
	}
	if opts.database != "none" {
		data.DatabaseName = map[string]string{"postgres": "PostgreSQL", "mysql": "MySQL"}[opts.database]
		data.Components = append(data.Components, opts.database)
		data.Services = append(data.Services, opts.database)
		data.ConfigSections = append(data.ConfigSections, "database")
	}
	if opts.telemetry != "none" {
		data.TelemetryName = map[string]string{"clickhouse": "ClickHouse", "tdengine": "TDengine"}[opts.telemetry]
		data.Components = append(data.Components, opts.telemetry)
		data.Services = append(data.Services, opts.telemetry)
		data.ConfigSections = append(data.ConfigSections, "telemetry")
	}
	if opts.redis {
		data.Components = append(data.Components, "redis")
		data.Services = append(data.Services, "redis")
		data.ConfigSections = append(data.ConfigSections, "redis")
	}
	if opts.mqtt {
		data.Components = append(data.Components, "mqtt")
		data.Services = append(data.Services, "mosquitto")
		data.ConfigSections = append(data.ConfigSections, "mqtt")
	}
	if opts.redisStream {
		data.Components = append(data.Components, "redis-stream")
	}
	if data.EmbedFrontend {
		data.Components = append(data.Components, "frontend-embed")
	}
	if data.UISDKFrontend {
		data.Components = append(data.Components, "Vue 3 + UI SDK")
	}
	data.ConfigSections = append(data.ConfigSections, "cors", "log")

	tmpl, err := template.New("README").Funcs(template.FuncMap{"join": strings.Join}).Parse(readmeSource)
	if err != nil {
		return fmt.Errorf("parse README template: %w", err)
	}
	var result strings.Builder
	if err := tmpl.Execute(&result, data); err != nil {
		return fmt.Errorf("render README: %w", err)
	}
	return os.WriteFile(filepath.Join(root, "README.md"), []byte(result.String()), 0o644)
}
