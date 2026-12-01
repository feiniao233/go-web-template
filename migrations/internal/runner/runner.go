package runner

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

type Runner struct {
	Name           string
	Files          embed.FS
	WithConnection func(context.Context, *sql.Conn) (database.Driver, error)
}

// StandaloneContext is used by the original synchronous migration entry points.
func StandaloneContext() context.Context {
	//arch:allow-background 兼容不接收 context 的独立迁移调用，连接等待仍受 30 秒上限约束。
	return context.Background()
}

func (r Runner) Up(ctx context.Context, db *sql.DB) error {
	return r.run(ctx, db, func(m *migrate.Migrate) error {
		return ignoreNoChange(m.Up())
	})
}

func (r Runner) Down(ctx context.Context, db *sql.DB, steps int) error {
	return r.run(ctx, db, func(m *migrate.Migrate) error {
		return ignoreNoChange(m.Steps(-steps))
	})
}

func ignoreNoChange(err error) error {
	if errors.Is(err, migrate.ErrNoChange) {
		return nil
	}
	return err
}

func (r Runner) Version(ctx context.Context, db *sql.DB) (uint, bool, error) {
	var version uint
	var dirty bool
	err := r.run(ctx, db, func(m *migrate.Migrate) error {
		var err error
		version, dirty, err = m.Version()
		if errors.Is(err, migrate.ErrNilVersion) {
			version, dirty = 0, false
			return nil
		}
		return err
	})
	return version, dirty, err
}

func (r Runner) run(ctx context.Context, db *sql.DB, operation func(*migrate.Migrate) error) (err error) {
	source, err := iofs.New(r.Files, ".")
	if err != nil {
		return err
	}
	defer source.Close() // The source is an embedded filesystem.

	waitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	conn, err := db.Conn(waitCtx)
	cancel()
	if err != nil {
		return err
	}
	driver, err := r.WithConnection(ctx, conn)
	if err != nil {
		_ = conn.Close()
		return err
	}
	// WithConnection 创建的驱动只拥有 conn，关闭后业务池仍可使用。
	defer func() {
		if closeErr := driver.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	m, err := migrate.NewWithInstance("iofs", source, r.Name, driver)
	if err != nil {
		return err
	}
	return operation(m)
}
