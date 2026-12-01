package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdaptReadmeComponents(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, database := range []string{"postgres", "mysql", "none"} {
		for _, telemetry := range []string{"clickhouse", "tdengine", "none"} {
			for _, redisMode := range []string{"none", "cache", "stream"} {
				for _, mqtt := range []bool{false, true} {
					for _, frontend := range []string{"none", "embed", "ui-sdk"} {
						opts := options{
							module: "example.com/acme/device-service", name: "device-service",
							database: database, telemetry: telemetry,
							redis: redisMode != "none", redisStream: redisMode == "stream",
							mqtt: mqtt, frontend: frontend,
						}
						name := fmt.Sprintf("%s/%s/redis-%s/mqtt-%t/frontend-%s", database, telemetry, redisMode, mqtt, frontend)
						t.Run(name, func(t *testing.T) {
							root := t.TempDir()
							path := filepath.Join(root, "README.md")
							if err := os.WriteFile(path, fixture, 0o644); err != nil {
								t.Fatal(err)
							}
							if err := validate(&opts); err != nil {
								t.Fatal(err)
							}
							if err := adaptReadme(root, opts); err != nil {
								t.Fatal(err)
							}
							if err := replaceModule(root, opts.module, opts.name); err != nil {
								t.Fatal(err)
							}
							contents, err := os.ReadFile(path)
							if err != nil {
								t.Fatal(err)
							}
							checkReadmeComponents(t, string(contents), opts)
						})
					}
				}
			}
		}
	}
}

func checkReadmeComponents(t *testing.T, readme string, opts options) {
	t.Helper()
	contains := func(want bool, tokens ...string) {
		t.Helper()
		for _, token := range tokens {
			if strings.Contains(readme, token) != want {
				t.Errorf("README contains %q = %t, want %t", token, !want, want)
			}
		}
	}
	if !strings.HasPrefix(readme, "# "+opts.name+"\n") {
		t.Errorf("README title does not use project name %q", opts.name)
	}
	contains(false, "## 创建项目", "go run ./cmd/scaffold", "go-web-template", "-frontend=embed")
	contains(false, "{{", "}}")
	contains(true, "AGENTS.md", "docs/architecture.md", "Handler → Repository", "按需创建 Service", "config.example.yaml", "CONFIG_FILE", "HTTP_ADDR", "HTTP_WRITE_TIMEOUT", "LOG_FILE", "X-Request-ID", "/health", "/ready", "/version", "make test", "make build", "make release", "make compose-build", "docker compose --profile app up -d --no-build")
	contains(opts.database != "none", "DATABASE_DSN", "cmd/migrate", "MIGRATE_ON_START")
	for _, database := range []string{"postgres", "mysql"} {
		contains(opts.database == database, "migrations/"+database)
		if opts.database != database {
			contains(false, "platform/database/"+database)
		}
	}
	if opts.database != "none" {
		contains(true, "go run ./cmd/migrate -command up", "go run ./cmd/migrate -command down", "go run ./cmd/migrate -command version")
	}
	contains(opts.database == "postgres", "postgres://postgres:postgres@localhost:5432/app?sslmode=disable")
	contains(opts.database == "mysql", "root:root@tcp(localhost:3306)/app?charset=utf8mb4&parseTime=true&loc=UTC")
	contains(opts.telemetry == "clickhouse", "CLICKHOUSE_DSN", "clickhouse://app:app@localhost:9000/app?compress=lz4", "platform/clickhouse", "migrations/clickhouse")
	contains(opts.telemetry == "tdengine", "TDENGINE_DSN", "root:taosdata@ws(localhost:6041)/", "platform/tdengine", "migrations/tdengine")
	contains(opts.redis, "REDIS_URL", "redis://localhost:6379/0")
	if !opts.redis {
		contains(false, "platform/redis")
	}
	contains(opts.mqtt, "MQTT_URL", "integrations.MQTT.Subscribe", "platform/mqtt")
	contains(opts.redisStream, "redisstream.New", "redisstream.WithRetry", "redisstream.Reject", "platform/redisstream", "device-events", "message.Values")
	contains(opts.frontend != "none", "internal/httpapi/frontend")
	contains(opts.frontend == "embed", "`index.html`")
	contains(opts.frontend == "ui-sdk", "## UI SDK 前端", "npm --prefix web run dev")
	contains(true, "HTTP_SWAGGER_ENABLED", "/swagger/index.html", "/swagger/doc.json", "make swagger")
	if opts.database == "none" && opts.telemetry == "none" && !opts.redis && !opts.mqtt {
		contains(false, "docker compose up -d")
	}
	var services []string
	compose := renderCompose(opts)
	for _, service := range []string{"postgres", "mysql", "clickhouse", "tdengine", "redis", "mosquitto"} {
		if strings.Contains(compose, "\n  "+service+":\n") {
			services = append(services, service)
		}
	}
	if len(services) > 0 {
		contains(true, "docker compose up -d "+strings.Join(services, " ")+"\n")
	}
	openFence := false
	for line := range strings.SplitSeq(readme, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "```") {
			continue
		}
		if openFence && strings.TrimSpace(line) != "```" {
			t.Errorf("code fence is not closed before %q", line)
		}
		openFence = !openFence
	}
	if openFence {
		t.Error("README ends with an unclosed code fence")
	}
}

func TestReadmeDryRunUnchanged(t *testing.T) {
	root := t.TempDir()
	const original = "# go-web-template\n\nREADME remains untouched by dry-run.\n"
	for name, content := range map[string]string{
		"go.mod":    "module go-web-template\n\ngo 1.27\n",
		"README.md": original,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	if err := run(options{module: "example.com/acme/service", database: "none", telemetry: "none", dryRun: true}); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != original {
		t.Error("dry-run changed README")
	}
}
