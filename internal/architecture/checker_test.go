package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchitectureRules(t *testing.T) {
	for _, test := range []struct {
		name, path, source, want string
	}{
		{"background task", "internal/widget/worker.go", `package widget; import "context"; func run(){ _ = context.Background() }`, "inherit the application context"},
		{"background alias", "internal/widget/worker.go", `package widget; import c "context"; var root = c.Background`, "inherit the application context"},
		{"TODO", "internal/widget/repository.go", `package widget; import c "context"; var root = c.TODO()`, "context.TODO"},
		{"context dot import", "internal/widget/worker.go", `package widget; import . "context"; var root = Background()`, "dot import"},
		{"inherited context", "internal/widget/worker.go", `package widget; import "context"; func run(ctx context.Context){ ctx, cancel := context.WithCancel(ctx); defer cancel(); _ = ctx }`, ""},
		{"root exception", "cmd/server/main.go", "package main\nimport c \"context\"\nfunc main(){\n//arch:allow-background signal-controlled process root\n_ = c.Background()\n}", ""},
		{"empty exception", "internal/widget/worker.go", "package widget\nimport \"context\"\nfunc run(){\n//arch:allow-background \n_ = context.Background()\n}", "inherit the application context"},
		{"distant exception", "internal/widget/worker.go", "package widget\nimport \"context\"\n//arch:allow-background explanation\n\nfunc run(){ _ = context.Background() }", "inherit the application context"},
		{"production migration", "internal/widget/repository.go", `package widget; func init(){ db.AutoMigrate(&Widget{}) }`, "explicit migrations"},
		{"command migration", "cmd/setup/main.go", `package main; var migrate = db.AutoMigrate`, "explicit migrations"},
		{"Service Gin", "internal/widget/service.go", `package widget; import g "github.com/gin-gonic/gin"; var _ *g.Context`, "Service must not depend on HTTP"},
		{"Service HTTP", "internal/widget/send.go", `package widget; import "net/http"; func (s *Service) Send(r *http.Request){}`, "Service must not depend on HTTP"},
		{"business transport", "internal/widget/repository.go", `package widget; import _ "example.org/project/internal/httpapi/response"`, "business packages must not depend"},
		{"business bootstrap", "internal/widget/model.go", `package widget; import _ "example.org/project/internal/bootstrap"`, "business packages must not depend"},
		{"business storage", "internal/widget/query.go", `package widget; import _ "example.org/project/internal/storage"`, "business packages must not depend"},
		{"business integration", "internal/widget/mqttingress/handler.go", `package mqttingress; import _ "example.org/project/internal/integration"`, "business packages must not depend"},
		{"business peer", "internal/widget/service.go", `package widget; import _ "example.org/project/internal/customer"`, ""},
		{"HTTP raw driver", "internal/httpapi/widget/handler.go", `package widget; import _ "github.com/jackc/pgx/v5"`, "must use a Repository"},
		{"HTTP SQL alias", "internal/httpapi/widget/handler.go", `package widget; import driver "database/sql"; var _ driver.DB`, "must use a Repository"},
		{"HTTP wrapped database", "internal/httpapi/widget/handler.go", `package widget; import _ "example.org/project/internal/platform/database"`, "must use a Repository"},
		{"HTTP handle", "internal/httpapi/widget/handler.go", `package widget; func handle(){ stores.Primary.ORM().Find(nil) }`, "must not access persistence handle"},
		{"Service database import", "internal/widget/service.go", `package widget; import _ "gorm.io/gorm"`, "must use a Repository"},
		{"Service private handle", "internal/widget/service.go", `package widget; func load(){ s.repository.db.Find(nil) }`, "must not access persistence handle"},
		{"Service alias", "internal/widget/query_service.go", `package widget; func load(){ r := s.repository; r.db.Find(nil) }`, "must not access persistence handle"},
		{"Service receiver in other file", "internal/widget/backfill.go", `package widget; func (s *WidgetService) Load(){ s.repository.db.Find(nil) }`, "must not access persistence handle"},
		{"Service generic receiver", "internal/widget/backfill.go", `package widget; func (s *WidgetService[T]) Load(){ s.repository.db.Find(nil) }`, "must not access persistence handle"},
		{"platform business dependency", "internal/platform/mqtt/mqtt.go", `package mqtt; import _ "example.org/project/internal/widget"`, "must not depend on application packages"},
		{"platform HTTP dependency", "internal/platform/mqtt/mqtt.go", `package mqtt; import _ "example.org/project/internal/httpapi"`, "must not depend on application packages"},
		{"platform bootstrap dependency", "internal/platform/mqtt/mqtt.go", `package mqtt; import _ "example.org/project/internal/bootstrap"`, "must not depend on application packages"},
		{"platform storage dependency", "internal/platform/mqtt/mqtt.go", `package mqtt; import _ "example.org/project/internal/storage"`, "must not depend on application packages"},
		{"platform integration dependency", "internal/platform/mqtt/mqtt.go", `package mqtt; import _ "example.org/project/internal/integration"`, "must not depend on application packages"},
		{"bootstrap SQL", "internal/bootstrap/bootstrap.go", `package bootstrap; func run(){ stores.Primary.ORM().Exec("DELETE FROM notes") }`, "instead of executing SQL"},
		{"bootstrap raw query", "internal/bootstrap/bootstrap.go", `package bootstrap; func run(){ db.QueryContext(ctx, "SELECT 1") }`, "instead of executing SQL"},
		{"bootstrap migration", "internal/bootstrap/bootstrap.go", `package bootstrap; func run(){ db.AutoMigrate(&Note{}) }`, "instead of executing SQL"},
		{"bootstrap SQL method value", "internal/bootstrap/bootstrap.go", `package bootstrap; func run(){ execute := db.Exec; execute("DELETE FROM notes") }`, "instead of executing SQL"},
		{"bootstrap handle assembly", "internal/bootstrap/bootstrap.go", `package bootstrap; func run(){ repository := note.NewRepository(stores.Primary.ORM()); _ = repository }`, ""},
		{"simple HTTP repository", "internal/httpapi/widget/handler.go", `package widget; import "example.org/project/internal/widget"; func load(r *widget.Repository){ r.List() }`, ""},
		{"Service repository", "internal/widget/service.go", `package widget; func load(){ s.repository.List() }`, ""},
		{"repository SQL", "internal/widget/repository.go", `package widget; import "database/sql"; type Repository struct { db *sql.DB }; func (r *Repository) Load(){ r.db.Query("SELECT 1") }`, ""},
		{"platform peer dependency", "internal/platform/database/mysql/mysql.go", `package mysql; import _ "example.org/project/internal/platform/database"`, ""},
		{"unrelated external module", "internal/platform/mqtt/mqtt.go", `package mqtt; import _ "example.org/project-extra/internal/widget"`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			violations, err := checkSource("example.org/project", test.path, []byte(test.source))
			if err != nil {
				t.Fatal(err)
			}
			if test.want == "" {
				if len(violations) != 0 {
					t.Fatalf("unexpected violations: %v", violations)
				}
				return
			}
			if len(violations) == 0 || !strings.Contains(strings.Join(violations, "\n"), test.want) {
				t.Fatalf("violations = %v, want %q", violations, test.want)
			}
		})
	}
}

func TestProjectUsesGeneratedModuleAndSkipsFixtures(t *testing.T) {
	root := t.TempDir()
	for path, source := range map[string]string{
		"go.mod":                              "module company.example/new-project\n\ngo 1.27\n",
		"internal/platform/mqtt/mqtt.go":      `package mqtt; import _ "company.example/new-project/internal/device"`,
		"internal/httpapi/handler_test.go":    "not Go source",
		"internal/httpapi/testdata/broken.go": "not Go source",
		"internal/vendor/broken.go":           "not Go source",
		"cmd/scaffold/main.go":                "not Go source",
		"cmd/setup/main.go":                   `package main; func main(){ db.AutoMigrate(nil) }`,
		"internal/widget/repository_test.go":  `package widget; func setup(){ db.AutoMigrate(nil) }`,
	} {
		absolute := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	violations, err := checkProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 2 || !strings.Contains(strings.Join(violations, "\n"), "company.example/new-project/internal/device") || !strings.Contains(strings.Join(violations, "\n"), "explicit migrations") {
		t.Fatalf("violations = %v, want generated-module dependency violation", violations)
	}
}

func TestMalformedSourceFailsCheck(t *testing.T) {
	if _, err := checkSource("example.org/project", "internal/httpapi/handler.go", []byte("not Go source")); err == nil {
		t.Fatal("malformed production source must fail the architecture check")
	}
}
