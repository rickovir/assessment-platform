// Package pgtest starts a throwaway, fully migrated Postgres for integration
// tests. Import it only from _test.go files.
//
//	cfg, db := pgtest.Start(t)
//
// Set SKIP_INTEGRATION=1 (or run go test -short) to skip on machines
// without Docker.
package pgtest

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/assessment-platform/api/internal/platform"
)

// Image matches infra/docker-compose.yml and CI.
const Image = "postgres:18-alpine"

// Skip skips t when integration tests are turned off.
func Skip(t testing.TB) {
	t.Helper()
	if os.Getenv("SKIP_INTEGRATION") != "" || testing.Short() {
		t.Skip("integration test skipped (SKIP_INTEGRATION or -short)")
	}
}

// StartEmpty runs Postgres in Docker and returns a test config pointing at
// it, without running migrations. The container stops when t ends.
func StartEmpty(t testing.TB) platform.Config {
	t.Helper()
	Skip(t)
	ctx := context.Background()
	ctr, err := postgres.Run(ctx, Image,
		postgres.WithDatabase("app"), postgres.WithUsername("app"), postgres.WithPassword("app"),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)
	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	t.Setenv("APP_ENV", "test")
	t.Setenv("DATABASE_URL", url)
	t.Setenv("JWT_KEYS", "")
	cfg, err := platform.LoadConfig()
	require.NoError(t, err)
	return cfg
}

// Start runs Postgres, applies every migration (River's and the modules')
// and returns the config and an open pool. Both are cleaned up when t ends.
func Start(t testing.TB) (platform.Config, *platform.DB) {
	t.Helper()
	cfg := StartEmpty(t)
	ctx := context.Background()
	var out bytes.Buffer
	require.NoError(t, platform.RunMigrate(ctx, cfg, []string{"up"}, &out), out.String())
	db, err := platform.OpenDB(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(db.Close)
	return cfg, db
}
