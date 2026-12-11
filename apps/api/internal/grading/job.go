package grading

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/identity"
)

// GradeSubmissionArgs is the grade_submission job: grade revision Revision
// of submission SubmissionID. A re-grade queues a new job for the next
// revision; the old one, if still waiting, then does nothing.
type GradeSubmissionArgs struct {
	CompanyID    uuid.UUID `json:"company_id"`
	SubmissionID uuid.UUID `json:"submission_id"`
	Revision     int       `json:"revision"`
}

// Kind is the job's stable name in river_job.kind.
func (GradeSubmissionArgs) Kind() string { return "grade_submission" }

// GradeSubmissionWorker runs grade_submission jobs in `app worker`.
type GradeSubmissionWorker struct {
	river.WorkerDefaults[GradeSubmissionArgs]
	Service *Service
	Runner  execution.CodeRunner
	// Poll is how often Result is polled; 0 means one second.
	Poll time.Duration
}

// Timeout bounds one attempt: 20 cases at the largest limits fit easily.
func (w *GradeSubmissionWorker) Timeout(*river.Job[GradeSubmissionArgs]) time.Duration {
	return 3 * time.Minute
}

// Work grades one submission in its company scope.
func (w *GradeSubmissionWorker) Work(ctx context.Context, job *river.Job[GradeSubmissionArgs]) error {
	ctx = identity.WithCompany(ctx, identity.CompanyID(job.Args.CompanyID))
	final := job.Attempt >= job.MaxAttempts
	return w.Service.GradeSubmission(ctx, w.Runner, SubmissionID(job.Args.SubmissionID), job.Args.Revision, w.Poll, final)
}

// RegisterWorkers adds M6's job workers to the worker registry.
func RegisterWorkers(workers *river.Workers, svc *Service, runner execution.CodeRunner) {
	river.AddWorker(workers, &GradeSubmissionWorker{Service: svc, Runner: runner})
}
