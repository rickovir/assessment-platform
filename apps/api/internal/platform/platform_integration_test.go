package platform_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/assessment-platform/api/internal/platform"
)

// startPostgres runs a throwaway Postgres in Docker. Set
// SKIP_INTEGRATION=1 to skip on machines without Docker.
func startPostgres(t *testing.T) platform.Config {
	t.Helper()
	if os.Getenv("SKIP_INTEGRATION") != "" || testing.Short() {
		t.Skip("integration test skipped")
	}
	ctx := context.Background()
	ctr, err := postgres.Run(ctx, "postgres:18-alpine",
		postgres.WithDatabase("app"), postgres.WithUsername("app"), postgres.WithPassword("app"),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)
	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	t.Setenv("APP_ENV", "test")
	t.Setenv("DATABASE_URL", url)
	cfg, err := platform.LoadConfig()
	require.NoError(t, err)
	return cfg
}

func TestMigrateUpDownUp(t *testing.T) {
	cfg := startPostgres(t)
	ctx := context.Background()
	var out bytes.Buffer

	require.NoError(t, platform.RunMigrate(ctx, cfg, []string{"up"}, &out))
	assert.Contains(t, out.String(), "dirty=false")
	require.NoError(t, platform.RunMigrate(ctx, cfg, []string{"down", "all"}, &out))
	require.NoError(t, platform.RunMigrate(ctx, cfg, []string{"up"}, &out))
	// A second up is a no-op, not an error.
	require.NoError(t, platform.RunMigrate(ctx, cfg, []string{"up"}, &out))
}

func TestJobsRunOnlyWhenTransactionCommits(t *testing.T) {
	cfg := startPostgres(t)
	ctx := context.Background()

	db, err := platform.OpenDB(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(db.Close)
	require.ErrorIs(t, platform.CheckJobTables(ctx, db), platform.ErrJobTablesMissing)
	require.NoError(t, platform.RunMigrate(ctx, cfg, []string{"up"}, &bytes.Buffer{}))
	require.NoError(t, platform.CheckJobTables(ctx, db))

	jobs, err := platform.NewJobs(db, cfg, platform.NewWorkers(), nil)
	require.NoError(t, err)
	done, cancelSub := jobs.Client().Subscribe(river.EventKindJobCompleted)
	t.Cleanup(cancelSub)
	require.NoError(t, jobs.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = jobs.Stop(stopCtx)
	})

	// Rolled back: the job must never exist.
	errRollback := errors.New("rollback on purpose")
	err = db.InTx(ctx, func(tx pgx.Tx) error {
		_, err := jobs.InsertTx(ctx, tx, platform.NoopArgs{Message: "rolled back"}, nil)
		require.NoError(t, err)
		return errRollback
	})
	require.ErrorIs(t, err, errRollback)

	// Committed: the worker picks it up.
	var inserted *rivertype.JobInsertResult
	require.NoError(t, db.InTx(ctx, func(tx pgx.Tx) error {
		inserted, err = jobs.InsertTx(ctx, tx, platform.NoopArgs{Message: "committed"}, nil)
		return err
	}))

	select {
	case ev := <-done:
		assert.Equal(t, inserted.Job.ID, ev.Job.ID)
		assert.Equal(t, rivertype.JobStateCompleted, ev.Job.State)
	case <-time.After(10 * time.Second):
		t.Fatal("job was not worked within 10s")
	}

	var total int
	require.NoError(t, db.QueryRow(ctx, "SELECT count(*) FROM river_job WHERE kind = 'noop'").Scan(&total))
	assert.Equal(t, 1, total, "the rolled-back job must not exist")
}
