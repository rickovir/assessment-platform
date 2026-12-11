package grading

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// ProgrammingGrader reads the score of an answer's latest Submit (FR-15).
// The score is the sum of the weights of passed cases; it is pending while
// the submission is queued or running. No submit scores 0; a submission
// that ended in error scores 0 until a recruiter re-grades it.
type ProgrammingGrader struct {
	Submissions Submissions
}

// Type implements Grader.
func (ProgrammingGrader) Type() library.ModuleType { return library.ModuleProgramming }

// Grade implements Grader.
func (g ProgrammingGrader) Grade(ctx context.Context, q library.GradingQuestion, a Answer) (float64, bool, error) {
	if q.Type != library.ModuleProgramming {
		return 0, false, fmt.Errorf("grading: question %s is %s, not programming", q.ID, q.Type)
	}
	if a.SubmissionID == nil {
		return 0, false, nil
	}
	s, err := g.Submissions.Get(ctx, *a.SubmissionID)
	if err != nil {
		return 0, false, err
	}
	if s.Kind != KindSubmit || s.QuestionID != q.ID || s.AnswerID != a.ID {
		return 0, false, apperr.New(apperr.CodeValidation, "submission does not belong to this answer")
	}
	switch s.Status {
	case StatusGraded:
		return *s.Score, false, nil
	case StatusError:
		return 0, false, nil
	default:
		return 0, true, nil
	}
}

// plannedCase is one case a submission runs, with what M6 records of it.
type plannedCase struct {
	TestCaseID *uuid.UUID
	Position   int
	IsSample   bool
	Weight     float64
	Custom     bool
	Case       execution.TestCase
}

// planCases picks the cases a submission runs: every case for a Submit;
// the sample cases, or the one custom input, for a Run.
func planCases(q library.GradingQuestion, kind Kind, customStdin *string) ([]plannedCase, error) {
	if kind == KindRun && customStdin != nil {
		return []plannedCase{{Custom: true, IsSample: true, Case: execution.TestCase{Stdin: *customStdin}}}, nil
	}
	var out []plannedCase
	for _, c := range q.Cases {
		if kind == KindRun && !c.IsSample {
			continue
		}
		id := c.ID
		out = append(out, plannedCase{
			TestCaseID: &id, Position: c.Position, IsSample: c.IsSample, Weight: c.Weight,
			Case: execution.TestCase{Stdin: c.Stdin, ExpectedOutput: c.ExpectedOutput},
		})
	}
	if len(out) == 0 {
		if kind == KindRun {
			return nil, apperr.Validation(map[string]string{"custom_stdin": "this question has no sample cases; run it with custom input"})
		}
		return nil, apperr.New(apperr.CodeValidation, "this question has no test cases")
	}
	return out, nil
}

// scoreCases pairs each planned case with its result. score is the sum of
// the weights of passed cases, possible the sum of all weights. A custom
// input that ran to the end is CaseRan, never a pass or a wrong answer.
func scoreCases(plan []plannedCase, res execution.RunResult) (cases []CaseResult, score, possible float64, err error) {
	if len(res.Cases) != len(plan) {
		return nil, 0, 0, fmt.Errorf("%w: %d results for %d cases", execution.ErrUnavailable, len(res.Cases), len(plan))
	}
	cases = make([]CaseResult, len(plan))
	for i, p := range plan {
		r := res.Cases[i]
		st := CaseStatus(r.Status)
		if p.Custom && (r.Status == execution.StatusAccepted || r.Status == execution.StatusWrongAnswer) {
			st = CaseRan
		}
		passed := !p.Custom && r.Status.Passed()
		cases[i] = CaseResult{
			TestCaseID: p.TestCaseID, Position: p.Position, IsSample: p.IsSample, Weight: p.Weight,
			Status: st, Passed: passed, TimeMs: int(r.Time.Milliseconds()), MemoryKB: r.MemoryKB,
			Stdout: r.Stdout, Stderr: r.Stderr, CompileOutput: r.CompileOutput, Message: r.Message,
			Truncated: r.Truncated, Judge0Token: r.Token,
		}
		possible += p.Weight
		if passed {
			score += p.Weight
		}
	}
	return cases, Round2(score), Round2(possible), nil
}
