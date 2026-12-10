package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"github.com/assessment-platform/api/db/sqlc"
)

// Jobs is the River job queue. The API process uses it insert-only; the
// worker process (app worker) also runs the registered workers.
//
// Modules enqueue inside their own transaction so a job exists only if the
// data it refers to was committed:
//
//	err := db.InTx(ctx, func(tx pgx.Tx) error {
//	    id, err := repo.WithTx(tx).CreateSubmission(ctx, ...)
//	    if err != nil { return err }
//	    _, err = jobs.InsertTx(ctx, tx, GradeSubmissionArgs{SubmissionID: id}, nil)
//	    return err
//	})
type Jobs struct {
	client *river.Client[pgx.Tx]
}

// NewWorkers returns an empty worker registry. Each module registers its
// workers with river.AddWorker in its own Register function.
func NewWorkers() *river.Workers {
	w := river.NewWorkers()
	river.AddWorker(w, &NoopWorker{})
	return w
}

// NewJobs builds the job client. Pass workers == nil for an insert-only
// client (app serve); pass the registry to run jobs (app worker).
func NewJobs(db *DB, cfg Config, workers *river.Workers, logger *slog.Logger) (*Jobs, error) {
	rc := &river.Config{
		Logger:      logger,
		MaxAttempts: cfg.JobMaxAttempts,
		JobTimeout:  5 * time.Minute,
	}
	if workers != nil {
		rc.Workers = workers
		rc.Queues = map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: cfg.WorkerConcurrency},
		}
	}
	client, err := river.NewClient(riverpgxv5.New(db.Pool), rc)
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}
	return &Jobs{client: client}, nil
}

// InsertTx enqueues a job in the caller's transaction.
func (j *Jobs) InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return j.client.InsertTx(ctx, tx, args, opts)
}

// Insert enqueues a job outside any transaction. Prefer InsertTx when the
// job refers to rows written in the same request.
func (j *Jobs) Insert(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return j.client.Insert(ctx, args, opts)
}

// Client exposes the River client for subscriptions and tests.
func (j *Jobs) Client() *river.Client[pgx.Tx] { return j.client }

// Start begins fetching and working jobs. Only valid with workers.
func (j *Jobs) Start(ctx context.Context) error { return j.client.Start(ctx) }

// Stop stops fetching new jobs and waits for running jobs until ctx ends,
// then cancels whatever is still running so River can retry it later.
func (j *Jobs) Stop(ctx context.Context) error {
	err := j.client.Stop(ctx)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		hardCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return j.client.StopAndCancel(hardCtx)
	}
	return err
}

// ErrJobTablesMissing means `app migrate up` has not been run.
var ErrJobTablesMissing = errors.New("river job tables are missing: run `app migrate up` (or `make migrate`) first")

// CheckJobTables returns ErrJobTablesMissing when River's tables do not exist.
func CheckJobTables(ctx context.Context, q sqlc.DBTX) error {
	ok, err := sqlc.New(q).JobTablesExist(ctx)
	if err != nil {
		return fmt.Errorf("check river tables: %w", err)
	}
	if !ok {
		return ErrJobTablesMissing
	}
	return nil
}

// NoopArgs is M0's sample job. It proves the enqueue-in-transaction and
// worker pipeline end to end and is safe to enqueue at any time.
type NoopArgs struct {
	Message string `json:"message"`
}

// Kind is the job's stable name in river_job.kind.
func (NoopArgs) Kind() string { return "noop" }

// NoopWorker logs the job's message.
type NoopWorker struct {
	river.WorkerDefaults[NoopArgs]
}

// Work handles one noop job.
func (w *NoopWorker) Work(ctx context.Context, job *river.Job[NoopArgs]) error {
	slog.InfoContext(ctx, "noop job worked", "job_id", job.ID, "message", job.Args.Message)
	return nil
}
