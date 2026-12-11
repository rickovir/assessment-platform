package platform_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/pgtest"
)

// startPostgres runs a throwaway Postgres without migrations.
func startPostgres(t *testing.T) platform.Config {
	t.Helper()
	return pgtest.StartEmpty(t)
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
