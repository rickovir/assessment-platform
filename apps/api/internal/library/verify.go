package library

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/identity"
)

// VerifyArgs is the verify_question job: run question QuestionID's reference
// solution, as it was at Revision, against every test case.
type VerifyArgs struct {
	CompanyID  uuid.UUID `json:"company_id"`
	QuestionID uuid.UUID `json:"question_id"`
	Revision   int       `json:"revision"`
}

// Kind is the job's stable name in river_job.kind.
func (VerifyArgs) Kind() string { return "verify_question" }

// VerifyWorker runs verify_question jobs in `app worker`.
type VerifyWorker struct {
	river.WorkerDefaults[VerifyArgs]
	Service *Service
	Runner  execution.CodeRunner
	// Poll is how often Result is polled; 0 means one second.
	Poll time.Duration
}

// Timeout bounds one attempt: 20 cases at the largest limits fit easily.
func (w *VerifyWorker) Timeout(*river.Job[VerifyArgs]) time.Duration { return 3 * time.Minute }

// Work runs one verify job in the question's company scope.
func (w *VerifyWorker) Work(ctx context.Context, job *river.Job[VerifyArgs]) error {
	ctx = identity.WithCompany(ctx, identity.CompanyID(job.Args.CompanyID))
	final := job.Attempt >= job.MaxAttempts
	return w.Service.RunVerify(ctx, w.Runner, QuestionID(job.Args.QuestionID), job.Args.Revision, w.Poll, final)
}

// RegisterWorkers adds M3's job workers to the worker registry.
func RegisterWorkers(workers *river.Workers, svc *Service, runner execution.CodeRunner) {
	river.AddWorker(workers, &VerifyWorker{Service: svc, Runner: runner})
}

// RunVerify runs the reference solution of question id through runner and
// records the outcome, unless the question changed since revision (then a
// newer Verify, or none, applies). A sandbox failure is returned so the job
// retries; on the final attempt it is recorded as status error instead.
func (s *Service) RunVerify(ctx context.Context, runner execution.CodeRunner, id QuestionID, revision int, poll time.Duration, final bool) error {
	if poll <= 0 {
		poll = time.Second
	}
	q, err := s.repo.GetQuestion(ctx, id)
	if err != nil {
		return err
	}
	if q.Revision != revision || q.Verification.Status != VerifyPending {
		slog.InfoContext(ctx, "verify skipped: question changed", "question_id", id.String())
		return nil
	}
	record := func(v Verification) error {
		stored, err := s.repo.SetVerifyResult(ctx, id, revision, v)
		if err == nil && !stored {
			slog.InfoContext(ctx, "verify result dropped: question changed", "question_id", id.String())
		}
		return err
	}
	if q.ReferenceLanguageID == nil {
		return record(Verification{Status: VerifyError, Message: "the reference solution has no language"})
	}
	lang, err := s.repo.GetLanguage(ctx, *q.ReferenceLanguageID)
	if err != nil {
		return err
	}

	req := execution.RunRequest{
		LanguageID: lang.Judge0ID,
		Source:     q.ReferenceSource,
		Limits:     runLimits(q.CPUTimeMs, q.MemoryKB),
		Compare:    runCompare(q.CompareMode),
	}
	for _, c := range q.TestCases {
		req.Cases = append(req.Cases, execution.TestCase{Stdin: c.Stdin, ExpectedOutput: c.ExpectedOutput})
	}

	res, err := run(ctx, runner, req, poll)
	switch {
	case errors.Is(err, execution.ErrInvalidRequest):
		return record(Verification{Status: VerifyError, Message: err.Error()})
	case err != nil && final:
		if rerr := record(Verification{Status: VerifyError, Message: "the code sandbox is unavailable; try Verify again"}); rerr != nil {
			return errors.Join(err, rerr)
		}
		return err
	case err != nil:
		return err
	}

	at := s.now()
	v := Verification{Status: VerifyPassed, VerifiedAt: &at, Cases: make([]VerifyCase, len(res.Cases))}
	for i, c := range res.Cases {
		tc := q.TestCases[i]
		v.Cases[i] = VerifyCase{
			Position: tc.Position, IsSample: tc.IsSample, Status: string(c.Status),
			TimeMs: c.Time.Milliseconds(), MemoryKB: c.MemoryKB, Stdout: c.Stdout, Stderr: c.Stderr,
			CompileOutput: c.CompileOutput, Message: c.Message,
		}
		if !c.Status.Passed() {
			v.Status = VerifyFailed
		}
	}
	if v.Status == VerifyFailed {
		v.VerifiedAt = nil
	}
	return record(v)
}

func run(ctx context.Context, runner execution.CodeRunner, req execution.RunRequest, poll time.Duration) (execution.RunResult, error) {
	id, err := runner.Submit(ctx, req)
	if err != nil {
		return execution.RunResult{}, err
	}
	res, err := execution.Wait(ctx, runner, id, poll)
	if err != nil {
		return execution.RunResult{}, err
	}
	if len(res.Cases) != len(req.Cases) {
		return execution.RunResult{}, fmt.Errorf("%w: %d results for %d cases", execution.ErrUnavailable, len(res.Cases), len(req.Cases))
	}
	return res, nil
}

func runLimits(cpuMs, memKB *int) execution.Limits {
	var l execution.Limits
	if cpuMs != nil {
		l.CPUTime = time.Duration(*cpuMs) * time.Millisecond
	}
	if memKB != nil {
		l.MemoryKB = *memKB
	}
	return l
}

func runCompare(m CompareMode) execution.CompareMode {
	if m == CompareExact {
		return execution.CompareExact
	}
	return execution.CompareTrimmed
}
