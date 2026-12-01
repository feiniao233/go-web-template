package main

import (
	"cmp"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/module"
)

type options struct {
	module      string
	name        string
	database    string
	telemetry   string
	redis       bool
	mqtt        bool
	redisStream bool
	frontend    string
	dryRun      bool
}

func main() {
	var opts options
	flag.StringVar(&opts.module, "module", "", "Go module path")
	flag.StringVar(&opts.name, "name", "", "service name")
	flag.StringVar(&opts.database, "database", "postgres", "postgres, mysql, or none")
	flag.StringVar(&opts.telemetry, "telemetry", "none", "clickhouse, tdengine, or none")
	flag.BoolVar(&opts.redis, "redis", true, "include Redis")
	flag.BoolVar(&opts.mqtt, "mqtt", false, "include MQTT client")
	flag.BoolVar(&opts.redisStream, "redis-stream", false, "include Redis Stream consumer")
	flag.StringVar(&opts.frontend, "frontend", "none", "ui-sdk, embed, or none")
	flag.BoolVar(&opts.dryRun, "dry-run", false, "show changes without writing")
	flag.Parse()
	if err := run(opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(opts options) error {
	if err := validate(&opts); err != nil {
		return err
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || !strings.HasPrefix(string(goMod), "module go-web-template\n") {
		return fmt.Errorf("run scaffold once from an uninitialized go-web-template root")
	}
	deletions := deletionList(opts)
	fmt.Printf("module=%s name=%s database=%s telemetry=%s redis=%t mqtt=%t redis-stream=%t frontend=%s\n", opts.module, opts.name, opts.database, opts.telemetry, opts.redis, opts.mqtt, opts.redisStream, opts.frontend)
	for _, path := range deletions {
		fmt.Printf("delete %s\n", path)
	}
	if opts.dryRun {
		return nil
	}
	stage, err := os.MkdirTemp("", "go-web-scaffold-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := stageProject(root, stage); err != nil {
		return fmt.Errorf("stage project: %w", err)
	}
	if err := generateProject(stage, opts, deletions); err != nil {
		return err
	}
	return publishProject(stage, root, deletions)
}

func generateProject(root string, opts options, deletions []string) error {
	for _, path := range deletions {
		if err := os.RemoveAll(filepath.Join(root, path)); err != nil {
			return fmt.Errorf("delete %s: %w", path, err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "internal/storage/storage.go"), []byte(renderStorage(opts)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "internal/integration/integration.go"), []byte(renderIntegrations(opts)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "compose.yaml"), []byte(renderCompose(opts)), 0o644); err != nil {
		return err
	}
	if err := filterExamples(root, opts); err != nil {
		return err
	}
	if err := adaptTests(root, opts.database); err != nil {
		return err
	}
	if err := configureRoutesAndBuild(root, opts); err != nil {
		return err
	}
	if err := adaptReadme(root, opts); err != nil {
		return err
	}
	if err := replaceModule(root, opts.module, opts.name); err != nil {
		return err
	}
	commands := [][]string{{"gofmt", "-w", "cmd", "internal", "migrations"}, {"go", "mod", "tidy"}}
	if opts.database == "none" {
		commands = append(commands, []string{"go", "tool", "swag", "init", "-d", "cmd/server,internal/httpapi", "-g", "main.go", "--outputTypes", "json", "-o", "internal/httpapi/swagger"})
	}
	commands = append(commands, []string{"go", "test", "./..."})
	for _, command := range commands {
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Dir = root
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("run %s: %w", strings.Join(command, " "), err)
		}
	}
	return nil
}

func adaptTests(root, database string) error {
	if database != "mysql" {
		return nil
	}
	for _, filename := range []string{"internal/note/repository_test.go", "internal/httpapi/note_test.go"} {
		path := filepath.Join(root, filename)
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		updated := strings.ReplaceAll(string(contents), "gorm.io/driver/postgres", "gorm.io/driver/mysql")
		updated = strings.ReplaceAll(updated, "postgres.New(postgres.Config{Conn: sqlDB})", "mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true})")
		updated = strings.ReplaceAll(updated, "`SELECT count(*) FROM \"notes\"`", "\"SELECT count(*) FROM `notes`\"")
		updated = strings.ReplaceAll(updated, "`SELECT * FROM \"notes\" ORDER BY id LIMIT $1 OFFSET $2`", "\"SELECT * FROM `notes` ORDER BY id LIMIT ? OFFSET ?\"")
		if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func validate(opts *options) error {
	opts.frontend = cmp.Or(opts.frontend, "none")
	if err := module.CheckPath(opts.module); err != nil {
		return fmt.Errorf("invalid module path: %w", err)
	}
	if opts.name == "" {
		parts := strings.Split(opts.module, "/")
		opts.name = parts[len(parts)-1]
	}
	if !regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]*$").MatchString(opts.name) {
		return fmt.Errorf("invalid service name %q", opts.name)
	}
	if opts.database != "postgres" && opts.database != "mysql" && opts.database != "none" {
		return fmt.Errorf("database must be postgres, mysql, or none")
	}
	if opts.telemetry != "clickhouse" && opts.telemetry != "tdengine" && opts.telemetry != "none" {
		return fmt.Errorf("telemetry must be clickhouse, tdengine, or none")
	}
	if opts.redisStream && !opts.redis {
		return fmt.Errorf("redis-stream requires redis")
	}
	if opts.frontend != "ui-sdk" && opts.frontend != "embed" && opts.frontend != "none" {
		return fmt.Errorf("frontend must be ui-sdk, embed, or none")
	}
	return nil
}

func deletionList(opts options) []string {
	paths := []string{"cmd/scaffold", ".github/workflows/scaffold.yml", "scripts/verify-scaffold.sh"}
	if opts.database == "none" {
		paths = append(paths, "cmd/migrate", "migrations/internal/runner", "internal/storage/storage_test.go", "internal/httpapi/note_test.go", "internal/httpapi/note", "internal/note", "internal/platform/database")
	}
	if opts.database != "postgres" {
		paths = append(paths, "internal/platform/database/postgres", "migrations/postgres")
	}
	if opts.database != "mysql" {
		paths = append(paths, "internal/platform/database/mysql", "migrations/mysql")
	}
	if opts.telemetry != "clickhouse" {
		paths = append(paths, "internal/platform/clickhouse", "migrations/clickhouse")
	}
	if opts.telemetry != "tdengine" {
		paths = append(paths, "internal/platform/tdengine", "migrations/tdengine")
	}
	if !opts.redis {
		paths = append(paths, "internal/platform/redis")
	}
	if !opts.mqtt {
		paths = append(paths, "internal/platform/mqtt", "deploy/mosquitto.conf")
	}
	if !opts.redisStream {
		paths = append(paths, "internal/platform/redisstream")
	}
	if opts.frontend == "none" {
		paths = append(paths, "internal/httpapi/frontend")
	}
	if opts.frontend != "ui-sdk" {
		paths = append(paths, "web")
	}
	return paths
}

func replaceModule(root, modulePath, name string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || path == filepath.Join(root, "web", "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		base := filepath.Base(path)
		ext := filepath.Ext(path)
		if ext != ".go" && ext != ".mod" && ext != ".md" && ext != ".yaml" && ext != ".yml" && base != "Dockerfile" && base != "Makefile" {
			return nil
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		updated := strings.ReplaceAll(string(contents), "go-web-template", modulePath)
		if base == "README.md" {
			updated = strings.Replace(updated, "# "+modulePath, "# "+name, 1)
		}
		if updated == string(contents) {
			return nil
		}
		return os.WriteFile(path, []byte(updated), 0o644)
	})
}

func filterExamples(root string, opts options) error {
	path := filepath.Join(root, "config.example.yaml")
	contents, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(filterYAMLExample(string(contents), opts)), 0o644)
}

func filterYAMLExample(contents string, opts options) string {
	lines := strings.Split(contents, "\n")
	kept := lines[:0]
	section := ""
	skipSection := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && len(line) == len(strings.TrimLeft(line, " \t")) {
			section, _, _ = strings.Cut(trimmed, ":")
			skipSection = (section == "database" && opts.database == "none") ||
				(section == "telemetry" && opts.telemetry == "none") ||
				(section == "redis" && !opts.redis) ||
				(section == "mqtt" && !opts.mqtt)
		}
		if skipSection {
			continue
		}
		if section == "telemetry" && ((opts.telemetry != "clickhouse" && strings.HasPrefix(trimmed, "clickhouse_dsn:")) ||
			(opts.telemetry != "tdengine" && strings.HasPrefix(trimmed, "tdengine_dsn:"))) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func renderIntegrations(opts options) string {
	base := `package integration

import (
	"github.com/sirupsen/logrus"

	"go-web-template/internal/config"
	"go-web-template/internal/health"
)

type Integrations struct{}

func Open(config.Config, *logrus.Logger) (*Integrations, error) { return &Integrations{}, nil }
func (*Integrations) Checks() []health.Check                    { return nil }
func (*Integrations) Close() error                              { return nil }
`
	if !opts.mqtt {
		return base
	}
	return `package integration

import (
	"fmt"

	"github.com/sirupsen/logrus"

	"go-web-template/internal/config"
	"go-web-template/internal/health"
	mqttclient "go-web-template/internal/platform/mqtt"
)

type Integrations struct {
	MQTT *mqttclient.Client
	checks []health.Check
}

func Open(cfg config.Config, logger *logrus.Logger) (*Integrations, error) {
	if cfg.MQTT.URL == "" { return nil, fmt.Errorf("MQTT_URL is required") }
	client, err := mqttclient.Open(mqttclient.Options{
		URL: cfg.MQTT.URL, ClientID: cfg.MQTT.ClientID, Username: cfg.MQTT.Username, Password: cfg.MQTT.Password,
		ConnectTimeout: cfg.MQTT.ConnectTimeout, KeepAlive: cfg.MQTT.KeepAlive, Logger: logger,
	})
	if err != nil { return nil, err }
	return &Integrations{MQTT: client, checks: []health.Check{{Name: "mqtt", Ping: client.Ping}}}, nil
}

func (i *Integrations) Checks() []health.Check { return i.checks }
func (i *Integrations) Close() error { return i.MQTT.Close() }
`
}

func renderCompose(opts options) string {
	var services, volumes strings.Builder
	var appEnvironment, dependencies strings.Builder
	services.WriteString("services:\n")
	if opts.database == "postgres" {
		services.WriteString("  postgres:\n    image: postgres:17-alpine\n    environment:\n      POSTGRES_DB: app\n      POSTGRES_PASSWORD: postgres\n    ports: [\"5432:5432\"]\n    volumes: [\"postgres-data:/var/lib/postgresql/data\"]\n    healthcheck:\n      test: [\"CMD-SHELL\", \"pg_isready -U postgres -d app\"]\n      interval: 2s\n      timeout: 2s\n      retries: 15\n")
		volumes.WriteString("  postgres-data:\n")
		appEnvironment.WriteString("      DATABASE_DSN: postgres://postgres:postgres@postgres:5432/app?sslmode=disable\n")
		dependencies.WriteString("      postgres:\n        condition: service_healthy\n")
	} else if opts.database == "mysql" {
		services.WriteString("  mysql:\n    image: mysql:8.4\n    environment:\n      MYSQL_DATABASE: app\n      MYSQL_ROOT_PASSWORD: root\n    ports: [\"3306:3306\"]\n    volumes: [\"mysql-data:/var/lib/mysql\"]\n    healthcheck:\n      test: [\"CMD\", \"mysqladmin\", \"ping\", \"-h\", \"127.0.0.1\", \"-proot\"]\n      interval: 3s\n      timeout: 2s\n      retries: 30\n")
		volumes.WriteString("  mysql-data:\n")
		appEnvironment.WriteString("      DATABASE_DSN: root:root@tcp(mysql:3306)/app?charset=utf8mb4&parseTime=true&loc=UTC\n")
		dependencies.WriteString("      mysql:\n        condition: service_healthy\n")
	}
	if opts.telemetry == "clickhouse" {
		services.WriteString("  clickhouse:\n    image: clickhouse/clickhouse-server:25.8-alpine\n    environment:\n      CLICKHOUSE_DB: app\n      CLICKHOUSE_USER: app\n      CLICKHOUSE_PASSWORD: app\n    ports: [\"8123:8123\", \"9000:9000\"]\n    volumes: [\"clickhouse-data:/var/lib/clickhouse\"]\n    healthcheck:\n      test: [\"CMD-SHELL\", \"clickhouse-client --user app --password app --query 'SELECT 1'\"]\n      interval: 3s\n      timeout: 2s\n      retries: 30\n")
		volumes.WriteString("  clickhouse-data:\n")
		appEnvironment.WriteString("      CLICKHOUSE_DSN: clickhouse://app:app@clickhouse:9000/app?compress=lz4\n")
		dependencies.WriteString("      clickhouse:\n        condition: service_healthy\n")
	} else if opts.telemetry == "tdengine" {
		services.WriteString("  tdengine:\n    image: tdengine/tdengine:3.3.6.0\n    ports: [\"6041:6041\"]\n    volumes: [\"tdengine-data:/var/lib/taos\"]\n")
		volumes.WriteString("  tdengine-data:\n")
		appEnvironment.WriteString("      TDENGINE_DSN: root:taosdata@ws(tdengine:6041)/\n")
		dependencies.WriteString("      tdengine:\n        condition: service_started\n")
	}
	if opts.redis {
		services.WriteString("  redis:\n    image: redis:7-alpine\n    ports: [\"6379:6379\"]\n    healthcheck:\n      test: [\"CMD\", \"redis-cli\", \"ping\"]\n      interval: 2s\n      timeout: 2s\n      retries: 15\n")
		appEnvironment.WriteString("      REDIS_URL: redis://redis:6379/0\n")
		dependencies.WriteString("      redis:\n        condition: service_healthy\n")
	}
	if opts.mqtt {
		services.WriteString("  mosquitto:\n    image: eclipse-mosquitto:2\n    ports: [\"1883:1883\"]\n    volumes: [\"./deploy/mosquitto.conf:/mosquitto/config/mosquitto.conf:ro\"]\n")
		appEnvironment.WriteString("      MQTT_URL: tcp://mosquitto:1883\n      MQTT_CLIENT_ID: " + opts.name + "\n")
		dependencies.WriteString("      mosquitto:\n        condition: service_started\n")
	}
	services.WriteString("  app:\n    profiles: [\"app\"]\n    build:\n      context: .\n      args:\n        VERSION: ${VERSION:-dev}\n        COMMIT: ${COMMIT:-unknown}\n        BUILD_TIME: ${BUILD_TIME:-}\n    environment:\n      HTTP_ADDR: \":8080\"\n")
	services.WriteString(appEnvironment.String())
	if dependencies.Len() > 0 {
		services.WriteString("    depends_on:\n" + dependencies.String())
	}
	services.WriteString("    ports: [\"8080:8080\"]\n    healthcheck:\n      test: [\"CMD\", \"wget\", \"-q\", \"-O\", \"-\", \"http://127.0.0.1:8080/ready\"]\n      interval: 10s\n      timeout: 2s\n      retries: 6\n")
	if volumes.Len() > 0 {
		services.WriteString("\nvolumes:\n" + volumes.String())
	}
	return services.String()
}
