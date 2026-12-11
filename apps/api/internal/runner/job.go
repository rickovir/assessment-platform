package runner

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// FinalizeAttemptArgs is the finalize_attempt job. It is queued when an
// attempt is created (for the test's deadline), when a module starts (for
// its deadline plus Grace) and when an attempt finishes (now, so the
// invitation is marked completed even if the request's own call failed).
// Every run is idempotent.
type FinalizeAttemptArgs struct {
	CompanyID uuid.UUID `json:"company_id"`
	AttemptID uuid.UUID `json:"attempt_id"`
}

// Kind is the job's stable name in river_job.kind.
func (FinalizeAttemptArgs) Kind() string { return "finalize_attempt" }

// FinalizeAttemptWorker runs finalize_attempt jobs in `app worker`.
type FinalizeAttemptWorker struct {
	river.WorkerDefaults[FinalizeAttemptArgs]
	Service *Service
}

// Timeout bounds one run: grading a module reads each question once.
func (w *FinalizeAttemptWorker) Timeout(*river.Job[FinalizeAttemptArgs]) time.Duration {
	return time.Minute
}

// Work finalizes one attempt in its company scope.
func (w *FinalizeAttemptWorker) Work(ctx context.Context, job *river.Job[FinalizeAttemptArgs]) error {
	ctx = identity.WithCompany(ctx, identity.CompanyID(job.Args.CompanyID))
	err := w.Service.Finalize(ctx, AttemptID(job.Args.AttemptID))
	if apperr.Is(err, apperr.CodeNotFound) {
		return nil // the attempt (or its test) was deleted
	}
	return err
}

// RegisterWorkers adds M5's job workers to the worker registry.
func RegisterWorkers(workers *river.Workers, svc *Service) {
	river.AddWorker(workers, &FinalizeAttemptWorker{Service: svc})
}
