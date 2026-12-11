package grading

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

func mcq(points library.Points) library.GradingQuestion {
	return library.GradingQuestion{
		ID: library.QuestionID(uuid.New()), Type: library.ModuleMCQ, MaxScore: points.Correct,
		CorrectOptionID: uuid.New(), Points: points,
	}
}

func TestGradeMCQ(t *testing.T) {
	q := mcq(library.Points{Correct: 2, Wrong: -0.5, Blank: 0})
	other := uuid.New()
	cases := []struct {
		name     string
		selected *library.OptionID
		want     float64
	}{
		{"correct", &q.CorrectOptionID, 2},
		{"wrong", &other, -0.5},
		{"blank", nil, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, GradeMCQ(q, c.selected))
			pts, pending, err := MCQGrader{}.Grade(context.Background(), q, Answer{SelectedOptionID: c.selected})
			require.NoError(t, err)
			assert.False(t, pending)
			assert.Equal(t, c.want, pts)
		})
	}
	// Spec default 1 / 0 / 0.
	def := mcq(library.Points{Correct: 1})
	assert.Equal(t, 1.0, GradeMCQ(def, &def.CorrectOptionID))
	assert.Equal(t, 0.0, GradeMCQ(def, &other))
}

func programming(cases ...library.GradingCase) library.GradingQuestion {
	q := library.GradingQuestion{ID: library.QuestionID(uuid.New()), Type: library.ModuleProgramming, Cases: cases}
	for _, c := range cases {
		q.MaxScore += c.Weight
	}
	return q
}

func gcase(pos int, sample bool, weight float64) library.GradingCase {
	return library.GradingCase{
		ID: uuid.New(), Position: pos, IsSample: sample, Weight: weight,
		Stdin: "in", ExpectedOutput: "out",
	}
}

func TestPlanCases(t *testing.T) {
	q := programming(gcase(0, true, 1), gcase(1, false, 2), gcase(2, true, 3))

	all, err := planCases(q, KindSubmit, nil)
	require.NoError(t, err)
	assert.Len(t, all, 3, "a submit runs every case")

	samples, err := planCases(q, KindRun, nil)
	require.NoError(t, err)
	require.Len(t, samples, 2, "a run runs the sample cases")
	assert.Equal(t, []int{0, 2}, []int{samples[0].Position, samples[1].Position})

	in := "5\n"
	custom, err := planCases(q, KindRun, &in)
	require.NoError(t, err)
	require.Len(t, custom, 1)
	assert.True(t, custom[0].Custom)
	assert.Nil(t, custom[0].TestCaseID)
	assert.Equal(t, "5\n", custom[0].Case.Stdin)

	hiddenOnly := programming(gcase(0, false, 1))
	_, err = planCases(hiddenOnly, KindRun, nil)
	assert.True(t, apperr.Is(err, apperr.CodeValidation), "a run with no sample and no custom input")

	_, err = planCases(programming(), KindSubmit, nil)
	assert.True(t, apperr.Is(err, apperr.CodeValidation))
}

func TestScoreCases(t *testing.T) {
	q := programming(gcase(0, true, 1), gcase(1, false, 2.5), gcase(2, false, 0.25))
	plan, err := planCases(q, KindSubmit, nil)
	require.NoError(t, err)

	cases := []struct {
		name     string
		statuses []execution.Status
		score    float64
	}{
		{"all pass", []execution.Status{execution.StatusAccepted}, 3.75},
		{"sum of passed weights", []execution.Status{execution.StatusAccepted, execution.StatusWrongAnswer, execution.StatusAccepted}, 1.25},
		{"time limit earns nothing", []execution.Status{execution.StatusTimeLimitExceeded, execution.StatusAccepted, execution.StatusRuntimeError}, 2.5},
		{"compilation error", []execution.Status{execution.StatusCompilationError}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var f execution.FakeRunner
			f.Script = execution.Statuses(c.statuses...)
			res := runFake(t, &f, plan)
			got, score, possible, err := scoreCases(plan, res)
			require.NoError(t, err)
			assert.Equal(t, c.score, score)
			assert.Equal(t, 3.75, possible)
			require.Len(t, got, 3)
			for i, r := range got {
				assert.Equal(t, r.Status == CaseAccepted, r.Passed)
				assert.Equal(t, plan[i].Weight, r.Weight)
				assert.NotEmpty(t, r.Judge0Token)
			}
		})
	}

	t.Run("custom input is ran, never passed", func(t *testing.T) {
		in := "1\n"
		plan, err := planCases(q, KindRun, &in)
		require.NoError(t, err)
		var f execution.FakeRunner
		f.Script = execution.Statuses(execution.StatusWrongAnswer)
		got, score, possible, err := scoreCases(plan, runFake(t, &f, plan))
		require.NoError(t, err)
		assert.Equal(t, CaseRan, got[0].Status)
		assert.False(t, got[0].Passed)
		assert.Zero(t, score)
		assert.Zero(t, possible)

		f.Script = execution.Statuses(execution.StatusRuntimeError)
		got, _, _, err = scoreCases(plan, runFake(t, &f, plan))
		require.NoError(t, err)
		assert.Equal(t, CaseRuntimeError, got[0].Status, "a crash still shows as a crash")
	})

	t.Run("missing results are a sandbox failure", func(t *testing.T) {
		_, _, _, err := scoreCases(plan, execution.RunResult{Done: true})
		assert.ErrorIs(t, err, execution.ErrUnavailable)
	})
}

func runFake(t *testing.T, f *execution.FakeRunner, plan []plannedCase) execution.RunResult {
	t.Helper()
	req := execution.RunRequest{LanguageID: 71, Source: "print(1)"}
	for _, p := range plan {
		req.Cases = append(req.Cases, p.Case)
	}
	id, err := f.Submit(context.Background(), req)
	require.NoError(t, err)
	res, err := execution.Wait(context.Background(), f, id, time.Millisecond)
	require.NoError(t, err)
	return res
}

// stubSubmissions returns fixed submissions by ID.
type stubSubmissions map[SubmissionID]Submission

func (s stubSubmissions) Create(context.Context, NewSubmission) (Submission, error) {
	panic("not used")
}

func (s stubSubmissions) Get(_ context.Context, id SubmissionID) (Submission, error) {
	sub, ok := s[id]
	if !ok {
		return Submission{}, apperr.New(apperr.CodeNotFound, "submission not found")
	}
	return sub, nil
}

func (s stubSubmissions) Latest(context.Context, AnswerID, Kind) (Submission, error) {
	panic("not used")
}

func TestProgrammingGrader(t *testing.T) {
	q := programming(gcase(0, true, 1), gcase(1, false, 3))
	answer := uuid.New()
	score := 3.0
	sub := func(st Status, kind Kind) (SubmissionID, Submission) {
		id := SubmissionID(uuid.New())
		s := Submission{ID: id, AnswerID: answer, QuestionID: q.ID, Kind: kind, Status: st}
		if st == StatusGraded {
			s.Score = &score
		}
		return id, s
	}
	stub := stubSubmissions{}
	add := func(st Status, kind Kind) *SubmissionID {
		id, s := sub(st, kind)
		stub[id] = s
		return &id
	}
	g := ProgrammingGrader{Submissions: stub}
	ctx := context.Background()

	cases := []struct {
		name    string
		id      *SubmissionID
		points  float64
		pending bool
	}{
		{"never submitted", nil, 0, false},
		{"graded", add(StatusGraded, KindSubmit), 3, false},
		{"queued", add(StatusQueued, KindSubmit), 0, true},
		{"running", add(StatusRunning, KindSubmit), 0, true},
		{"error scores 0 until re-graded", add(StatusError, KindSubmit), 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pts, pending, err := g.Grade(ctx, q, Answer{ID: answer, SubmissionID: c.id})
			require.NoError(t, err)
			assert.Equal(t, c.points, pts)
			assert.Equal(t, c.pending, pending)
		})
	}

	t.Run("a run is not an answer's score", func(t *testing.T) {
		_, _, err := g.Grade(ctx, q, Answer{ID: answer, SubmissionID: add(StatusGraded, KindRun)})
		assert.True(t, apperr.Is(err, apperr.CodeValidation))
	})
	t.Run("another answer's submission", func(t *testing.T) {
		_, _, err := g.Grade(ctx, q, Answer{ID: uuid.New(), SubmissionID: add(StatusGraded, KindSubmit)})
		assert.True(t, apperr.Is(err, apperr.CodeValidation))
	})
}

func TestRegistry(t *testing.T) {
	r := DefaultRegistry(stubSubmissions{})
	ctx := context.Background()

	q := mcq(library.Points{Correct: 1})
	pts, pending, err := r.Grade(ctx, q, Answer{SelectedOptionID: &q.CorrectOptionID})
	require.NoError(t, err)
	assert.Equal(t, 1.0, pts)
	assert.False(t, pending)

	pts, _, err = r.Grade(ctx, programming(gcase(0, true, 1)), Answer{})
	require.NoError(t, err)
	assert.Zero(t, pts)

	_, err = r.For("essay")
	assert.Error(t, err, "phase 1b graders are not registered")

	_, _, err = MCQGrader{}.Grade(ctx, programming(), Answer{})
	assert.Error(t, err, "a grader refuses another module type")
}

func TestCandidateView(t *testing.T) {
	s := Submission{Cases: []CaseResult{
		{IsSample: true, Stdout: "1", Stderr: "e", Message: "m", CompileOutput: "c"},
		{IsSample: false, Stdout: "secret", Stderr: "secret", Message: "secret", CompileOutput: "c", Status: CaseWrongAnswer},
	}}
	v := s.CandidateView()
	assert.Equal(t, "1", v.Cases[0].Stdout)
	assert.Empty(t, v.Cases[1].Stdout+v.Cases[1].Stderr+v.Cases[1].Message)
	assert.Equal(t, CaseWrongAnswer, v.Cases[1].Status)
	assert.Equal(t, "secret", s.Cases[1].Stdout, "the original is unchanged")
}
