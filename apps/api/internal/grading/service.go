package grading

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Library is what M6 reads from M3 (*library.Service implements it).
type Library interface {
	library.QuestionReader
	library.LanguageReader
}

// Enqueuer inserts a River job in a transaction (platform.Jobs).
type Enqueuer interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Service holds M6's rules. It implements Submissions; Regrade serves
// recruiters and GradeSubmission the grade_submission job.
type Service struct {
	repo   *Repository
	lib    Library
	jobs   Enqueuer      // nil: nothing can be graded (tests that only read)
	scores ScoreRecorder // nil until M5 is wired in
	now    func() time.Time
}

var _ Submissions = (*Service)(nil)

// NewService builds the service.
func NewService(repo *Repository, lib Library, jobs Enqueuer) *Service {
	return &Service{repo: repo, lib: lib, jobs: jobs, now: time.Now}
}

// SetScoreRecorder connects M5, which owns the attempt totals a graded or
// re-graded submit changes. Call it while wiring, before serving or
// working jobs. M5 needs Submissions first, so it cannot be a constructor
// argument.
func (s *Service) SetScoreRecorder(r ScoreRecorder) { s.scores = r }

var (
	errNoJobs     = apperr.New(apperr.CodeUnavailable, "code grading is not available")
	errRunsUsed   = apperr.New(apperr.CodeRateLimited, fmt.Sprintf("you have used all %d runs for this question", MaxRunsPerAnswer))
	errRunTooSoon = apperr.New(apperr.CodeRateLimited, fmt.Sprintf("wait %d seconds between runs", int(RunInterval/time.Second)))
)

// Create implements Submissions.
func (s *Service) Create(ctx context.Context, in NewSubmission) (Submission, error) {
	fields := map[string]string{}
	switch {
	case strings.TrimSpace(in.Source) == "":
		fields["source"] = "is required"
	case len(in.Source) > MaxSourceBytes:
		fields["source"] = "must be at most 64 KB"
	}
	if !in.Kind.Valid() {
		fields["kind"] = "must be run or submit"
	}
	if in.CustomStdin != nil {
		switch {
		case in.Kind != KindRun:
			fields["custom_stdin"] = "is only allowed on a run"
		case len(*in.CustomStdin) > MaxCustomStdin:
			fields["custom_stdin"] = "must be at most 256 KB"
		}
	}
	if len(fields) > 0 {
		return Submission{}, apperr.Validation(fields)
	}

	q, err := s.lib.GradingView(ctx, in.QuestionID)
	if err != nil {
		return Submission{}, err
	}
	if q.Type != library.ModuleProgramming {
		return Submission{}, apperr.Validation(map[string]string{"question_id": "is not a programming question"})
	}
	if _, err := planCases(q, in.Kind, in.CustomStdin); err != nil {
		return Submission{}, err
	}
	lang, err := s.lib.Language(ctx, in.LanguageID)
	if err != nil || !lang.Enabled {
		if err != nil && !apperr.Is(err, apperr.CodeNotFound) {
			return Submission{}, err
		}
		return Submission{}, apperr.Validation(map[string]string{"language_id": "is not an available language"})
	}
	if s.jobs == nil {
		return Submission{}, errNoJobs
	}

	var out Submission
	err = s.repo.InTx(ctx, func(r *Repository) error {
		if in.Kind == KindRun {
			n, last, err := r.RunStats(ctx, in.AnswerID)
			if err != nil {
				return err
			}
			switch {
			case n >= MaxRunsPerAnswer:
				return errRunsUsed
			case n > 0 && s.now().Sub(last) < RunInterval:
				return errRunTooSoon
			}
		}
		sub, err := r.CreateSubmission(ctx, in)
		if err != nil {
			return err
		}
		out = sub
		return s.enqueue(ctx, r, sub)
	})
	return out, err
}

// Get implements Submissions.
func (s *Service) Get(ctx context.Context, id SubmissionID) (Submission, error) {
	sub, err := s.repo.GetSubmission(ctx, id, false)
	if err != nil {
		return Submission{}, err
	}
	return s.withCases(ctx, sub)
}

// Latest implements Submissions.
func (s *Service) Latest(ctx context.Context, answerID AnswerID, kind Kind) (Submission, error) {
	sub, err := s.repo.LatestSubmission(ctx, answerID, kind)
	if err != nil {
		return Submission{}, err
	}
	return s.withCases(ctx, sub)
}

func (s *Service) withCases(ctx context.Context, sub Submission) (Submission, error) {
	cases, err := s.repo.ListCases(ctx, sub.ID)
	if err != nil {
		return Submission{}, err
	}
	sub.Cases = cases
	return sub, nil
}

// Regrade runs a Submit again against the question's current test cases
// (FR-16), for example after a test case was fixed. The old result is
// cleared at once and a new revision is queued; when it is graded, M5's
// ScoreRecorder updates the attempt totals.
func (s *Service) Regrade(ctx context.Context, id SubmissionID) (Submission, error) {
	if s.jobs == nil {
		return Submission{}, errNoJobs
	}
	var out Submission
	err := s.repo.InTx(ctx, func(r *Repository) error {
		cur, err := r.GetSubmission(ctx, id, true)
		if err != nil {
			return err
		}
		switch {
		case cur.Kind != KindSubmit:
			return apperr.New(apperr.CodeConflict, "only a submit can be re-graded, not a run")
		case !cur.Status.Done():
			return apperr.New(apperr.CodeConflict, "this submission is already being graded")
		}
		sub, err := r.RequeueSubmission(ctx, id)
		if err != nil {
			return err
		}
		out = sub
		return s.enqueue(ctx, r, sub)
	})
	return out, err
}

func (s *Service) enqueue(ctx context.Context, r *Repository, sub Submission) error {
	cid, err := identity.CompanyFromContext(ctx)
	if err != nil {
		return err
	}
	_, err = s.jobs.InsertTx(ctx, r.Tx(), GradeSubmissionArgs{
		CompanyID: cid.UUID(), SubmissionID: sub.ID.UUID(), Revision: sub.Revision,
	}, nil)
	if err != nil {
		return fmt.Errorf("enqueue grade_submission: %w", err)
	}
	return nil
}

// errSandbox is recorded when Judge0 kept failing until the last attempt.
const errSandbox = "the code sandbox was unavailable; a recruiter can re-grade this submission"

// GradeSubmission runs revision of submission id through runner and
// records the result, then tells M5 about a Submit. It is safe to run more
// than once: a stale revision is skipped, a finished one only repeats the
// call to M5, and a Judge0 batch already started is polled, not run again.
// A sandbox failure is returned so the job retries; on the final attempt
// the submission is marked error instead.
func (s *Service) GradeSubmission(ctx context.Context, runner execution.CodeRunner, id SubmissionID, revision int, poll time.Duration, final bool) error {
	if poll <= 0 {
		poll = time.Second
	}
	sub, err := s.repo.GetSubmission(ctx, id, false)
	if err != nil {
		return err
	}
	if sub.Revision != revision {
		slog.InfoContext(ctx, "grading skipped: submission was re-graded", "submission_id", id.String())
		return nil
	}
	if sub.Status.Done() {
		return s.record(ctx, sub)
	}
	if ok, err := s.repo.StartSubmission(ctx, id, revision); err != nil || !ok {
		return err
	}

	fail := func(msg string) error {
		done, _, err := s.finish(ctx, id, revision, finish{Status: StatusError, Error: &msg})
		if err != nil {
			return err
		}
		return s.record(ctx, done)
	}
	q, err := s.lib.GradingView(ctx, sub.QuestionID)
	if apperr.Is(err, apperr.CodeNotFound) {
		return fail("the question no longer exists")
	} else if err != nil {
		return err
	}
	plan, err := planCases(q, sub.Kind, sub.CustomStdin)
	if err != nil {
		return fail(err.Error())
	}
	lang, err := s.lib.Language(ctx, sub.LanguageID)
	if apperr.Is(err, apperr.CodeNotFound) {
		return fail("the language is no longer available")
	} else if err != nil {
		return err
	}
	req := execution.RunRequest{
		LanguageID: lang.Judge0ID, Source: sub.Source, Limits: q.RunLimits(), Compare: q.RunCompare(),
		Cases: make([]execution.TestCase, len(plan)),
	}
	for i, p := range plan {
		req.Cases[i] = p.Case
	}

	res, err := s.run(ctx, runner, sub, req, poll)
	var cases []CaseResult
	var score, possible float64
	if err == nil {
		cases, score, possible, err = scoreCases(plan, res)
	}
	switch {
	case errors.Is(err, execution.ErrInvalidRequest):
		return fail(err.Error())
	case err != nil && final:
		return errors.Join(err, fail(errSandbox))
	case err != nil:
		return err
	}

	if sub.Kind == KindSubmit {
		possible = Round2(q.MaxScore) // the question's max, even if a case was added since
	}
	at := s.now()
	done, ok, err := s.finish(ctx, id, revision, finish{
		Status: StatusGraded, Score: &score, MaxScore: &possible, GradedAt: &at, Cases: cases,
	})
	if err != nil || !ok {
		return err
	}
	return s.record(ctx, done)
}

// run submits req, or polls the batch a previous attempt of this job
// already started.
func (s *Service) run(ctx context.Context, runner execution.CodeRunner, sub Submission, req execution.RunRequest, poll time.Duration) (execution.RunResult, error) {
	if sub.batchID != "" {
		res, err := execution.Wait(ctx, runner, execution.BatchID(sub.batchID), poll)
		if !errors.Is(err, execution.ErrNotFound) {
			return res, err
		}
	}
	batch, err := runner.Submit(ctx, req)
	if err != nil {
		return execution.RunResult{}, err
	}
	if err := s.repo.SetBatch(ctx, sub.ID, sub.Revision, string(batch)); err != nil {
		return execution.RunResult{}, err
	}
	return execution.Wait(ctx, runner, batch, poll)
}

func (s *Service) finish(ctx context.Context, id SubmissionID, revision int, f finish) (Submission, bool, error) {
	var out Submission
	var ok bool
	err := s.repo.InTx(ctx, func(r *Repository) error {
		var err error
		out, ok, err = r.FinishSubmission(ctx, id, revision, f)
		return err
	})
	if err == nil && !ok {
		slog.InfoContext(ctx, "grading result dropped: submission was re-graded", "submission_id", id.String())
	}
	return out, ok, err
}

// record tells M5 that a Submit reached a final state.
func (s *Service) record(ctx context.Context, sub Submission) error {
	if sub.Kind != KindSubmit || !sub.Status.Done() {
		return nil
	}
	if s.scores == nil {
		slog.DebugContext(ctx, "no score recorder: attempt totals not updated", "submission_id", sub.ID.String())
		return nil
	}
	g := GradedSubmission{
		SubmissionID: sub.ID, AnswerID: sub.AnswerID, QuestionID: sub.QuestionID,
		Status: sub.Status, Revision: sub.Revision,
	}
	if sub.Status == StatusGraded && sub.Score != nil {
		g.Score = *sub.Score
	}
	if sub.MaxScore != nil {
		g.MaxScore = *sub.MaxScore
	}
	if err := s.scores.SubmissionGraded(ctx, g); err != nil {
		return fmt.Errorf("record score of submission %s: %w", sub.ID, err)
	}
	return nil
}
