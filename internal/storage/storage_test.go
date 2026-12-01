package storage

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	"go-web-template/internal/config"
)

func TestStartupMigrationReleasesConnection(t *testing.T) {
	dsn := os.Getenv("MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("set MIGRATION_TEST_DSN to a disposable database for the selected driver")
	}
	t.Setenv("DATABASE_DSN", dsn)
	t.Setenv("MIGRATE_ON_START", "true")
	t.Setenv("DB_MAX_OPEN_CONNS", "1")
	t.Setenv("DB_MAX_IDLE_CONNS", "1")
	cfg, err := config.Load("")
	require.NoError(t, err)
	stores, err := Open(t.Context(), cfg, logrus.New())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stores.Close()) })

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	require.NoError(t, stores.Primary.Ping(ctx))
}
