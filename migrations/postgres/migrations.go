package postgres

import (
	"context"
	"database/sql"
	"embed"

	"github.com/golang-migrate/migrate/v4/database"
	postgresdriver "github.com/golang-migrate/migrate/v4/database/postgres"

	"go-web-template/migrations/internal/runner"
)

//go:embed *.sql
var files embed.FS

var migrations = runner.Runner{
	Name:  "postgres",
	Files: files,
	WithConnection: func(ctx context.Context, conn *sql.Conn) (database.Driver, error) {
		return postgresdriver.WithConnection(ctx, conn, &postgresdriver.Config{})
	},
}

func Up(db *sql.DB) error { return UpContext(runner.StandaloneContext(), db) }

func Down(db *sql.DB, steps int) error { return DownContext(runner.StandaloneContext(), db, steps) }

func Version(db *sql.DB) (uint, bool, error) { return VersionContext(runner.StandaloneContext(), db) }

func UpContext(ctx context.Context, db *sql.DB) error { return migrations.Up(ctx, db) }

func DownContext(ctx context.Context, db *sql.DB, steps int) error {
	return migrations.Down(ctx, db, steps)
}

func VersionContext(ctx context.Context, db *sql.DB) (uint, bool, error) {
	return migrations.Version(ctx, db)
}
