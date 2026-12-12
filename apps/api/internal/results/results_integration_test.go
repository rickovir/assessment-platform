package results_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/identity/identitytest"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/platform/pgtest"
	"github.com/assessment-platform/api/internal/results"
	"github.com/assessment-platform/api/internal/runner"
	"github.com/assessment-platform/api/internal/server"
	"github.com/assessment-platform/api/internal/tests"
)

const python = library.LanguageID(1)

// env is one Postgres with the services of M3 to M7 and the HTTP router.
type env struct {
	cfg    platform.Config
	db     *platform.DB
	lib    *library.Service
	tests  *tests.Service
	grades *grading.Service
	run    *runner.Service
	res    *results.Service
	ids    *identity.Service
	router http.Handler
}

// seeded is a published test of one MCQ module (two questions) and one
// programming module (a sample case and a hidden case).
type seeded struct {
	ctx   context.Context
	test  tests.TestDetail
	mcq   tests.TestModule
	code  tests.TestModule
	mcqQs []library.Question
	codeQ library.QuestionID
}

func TestResultsIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db := pgtest.Start(t)
	logger := platform.NewLogger(io.Discard, "error", false)
	jobs, err := platform.NewJobs(db, cfg, nil, logger)
	require.NoError(t, err)
	e := &env{cfg: cfg, db: db}
	e.lib = library.NewService(library.NewRepository(db), jobs)
	e.tests = tests.NewService(tests.NewRepository(db), e.lib, jobs, server.TestOptions(cfg))
	e.grades = grading.NewService(grading.NewRepository(db), e.lib, jobs)
	e.run = server.NewRunner(cfg, db, e.lib, e.tests, e.grades, jobs)
	e.res = results.NewService(results.NewRepository(db), e.run, e.tests, e.lib, e.grades, nil)
	e.ids = identitytest.Service(t, cfg, db)
	e.router, err = server.New(server.Deps{Config: cfg, DB: db, Jobs: jobs})
	require.NoError(t, err)

	t.Run("company isolation: attempt detail", func(t *testing.T) {
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "attempt detail",
			Create: func(ctx context.Context) (string, error) {
				s := e.seed(t, ctx)
				return e.take(t, s, "Ann Lee", 2, execution.StatusAccepted).String(), nil
			},
			Read: func(ctx context.Context, id string) error {
				_, err := e.res.Attempt(ctx, runner.AttemptID(uuid.MustParse(id)))
				return err
			},
		})
	})

	t.Run("company isolation: review", func(t *testing.T) {
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "review",
			Create: func(ctx context.Context) (string, error) {
				s := e.seed(t, ctx)
				id := e.take(t, s, "Ann Lee", 2, execution.StatusAccepted)
				_, err := e.res.SaveReview(ctx, id, results.SaveReview{Rating: ptr(3), Notes: "ok"})
				return id.String(), err
			},
			Read: func(ctx context.Context, id string) error {
				// Saving is checked too: B must not overwrite A's review.
				if _, err := e.res.SaveReview(ctx, runner.AttemptID(uuid.MustParse(id)), results.SaveReview{Rating: ptr(1)}); err != nil {
					return err
				}
				_, err := e.res.Review(ctx, runner.AttemptID(uuid.MustParse(id)))
				return err
			},
		})
	})

	t.Run("company isolation: results list over HTTP", func(t *testing.T) {
		identitytest.AssertHTTPCompanyIsolation(t, cfg, db, e.router, identitytest.HTTPCase{
			Name: "results list",
			Create: func(ctx context.Context) (string, error) {
				s := e.seed(t, ctx)
				e.take(t, s, "Ann Lee", 2, execution.StatusAccepted)
				return s.test.ID.String(), nil
			},
			Path: func(id string) string { return "/api/v1/tests/" + id + "/results" },
		})
		identitytest.AssertHTTPCompanyIsolation(t, cfg, db, e.router, identitytest.HTTPCase{
			Name: "attempt detail",
			Create: func(ctx context.Context) (string, error) {
				s := e.seed(t, ctx)
				return e.take(t, s, "Ann Lee", 2, execution.StatusAccepted).String(), nil
			},
			Path: func(id string) string { return "/api/v1/attempts/" + id },
		})
	})

	t.Run("done when: sort by score, open a failing case, rate, export CSV that matches", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, e.ids, "review")
		s := e.seed(t, tenant.Ctx)
		top := e.take(t, s, "Ann Lee", 2, execution.StatusAccepted)                              // every answer right
		mid := e.take(t, s, "Bob Ray", 2, execution.StatusAccepted, execution.StatusWrongAnswer) // hidden case fails
		low := e.take(t, s, "=Cy Formula", 0, execution.StatusWrongAnswer)                       // nothing right
		open := e.open(t, s, "Dee Open")                                                         // still in progress
		_, err := e.run.StartModule(s.ctx, open, s.mcq.ID)
		require.NoError(t, err)
		_, err = e.tests.Invite(s.ctx, s.test.ID, tests.Invite{Emails: "never-" + uuid.NewString()[:6] + "@example.com"})
		require.NoError(t, err)

		c := recruiter{t: t, h: e.router, token: tenant.AccessToken}
		var list jsList
		c.json(http.MethodGet, "/api/v1/tests/"+s.test.ID.String()+"/results", nil, http.StatusOK, &list)
		require.Len(t, list.Items, 4)
		assert.Equal(t, 5, list.Invited)
		got := []uuid.UUID{list.Items[0].AttemptID, list.Items[1].AttemptID, list.Items[2].AttemptID, list.Items[3].AttemptID}
		assert.Equal(t, []uuid.UUID{top.UUID(), mid.UUID(), low.UUID(), open.UUID()}, got, "score, highest first; unscored last")
		assert.InDelta(t, 100, *list.Items[0].TotalScore, 0.001)
		assert.Less(t, *list.Items[1].TotalScore, 100.0)
		assert.Nil(t, list.Items[3].TotalScore)
		require.Len(t, list.Test.Modules, 2)
		require.Len(t, list.Items[3].Modules, 2)
		assert.Equal(t, "in_progress", list.Items[3].Modules[0].Status, "matched by test module, not start order")
		assert.Equal(t, "not_started", list.Items[3].Modules[1].Status)
		assert.Equal(t, s.mcq.ID.UUID(), list.Items[3].Modules[0].TestModuleID)

		// Sorting and filtering.
		c.json(http.MethodGet, "/api/v1/tests/"+s.test.ID.String()+"/results?sort=score&order=asc", nil, http.StatusOK, &list)
		assert.Equal(t, low.UUID(), list.Items[0].AttemptID)
		assert.Equal(t, open.UUID(), list.Items[3].AttemptID, "no score sorts last either way")
		c.json(http.MethodGet, "/api/v1/tests/"+s.test.ID.String()+"/results?sort=name&order=asc&status=finished", nil, http.StatusOK, &list)
		require.Len(t, list.Items, 3)
		assert.Equal(t, "=Cy Formula", list.Items[0].Candidate.Name)
		c.json(http.MethodGet, "/api/v1/tests/"+s.test.ID.String()+"/results?passed=true&q=ANN", nil, http.StatusOK, &list)
		require.Len(t, list.Items, 1)
		assert.Equal(t, top.UUID(), list.Items[0].AttemptID)
		c.do(http.MethodGet, "/api/v1/tests/"+s.test.ID.String()+"/results?sort=rank", nil, http.StatusUnprocessableEntity)
		c.do(http.MethodGet, "/api/v1/tests/"+s.test.ID.String()+"/results?passed=maybe", nil, http.StatusUnprocessableEntity)

		// The candidate's detail shows the failing hidden case with its input and output.
		var d jsDetail
		c.json(http.MethodGet, "/api/v1/attempts/"+mid.String(), nil, http.StatusOK, &d)
		assert.Equal(t, "Bob Ray", d.Candidate.Name)
		require.Len(t, d.Modules, 2)
		assert.Equal(t, s.mcq.ID.UUID(), d.Modules[0].TestModuleID)
		mcqMod := d.Modules[0]
		require.Len(t, mcqMod.Questions, 2)
		assert.Equal(t, 24, mcqMod.TimeSpentSec)
		for _, q := range mcqMod.Questions {
			require.Len(t, q.Options, 2)
			for _, o := range q.Options {
				assert.Equal(t, o.Correct, o.Selected, "Bob chose the correct options")
			}
		}
		codeQ := d.Modules[1].Questions[0]
		require.NotNil(t, codeQ.Code)
		require.NotNil(t, codeQ.Code.Submission)
		assert.Equal(t, "Python 3", deref(codeQ.Code.Language))
		assert.Equal(t, "graded", codeQ.Code.Submission.Status)
		require.Len(t, codeQ.Code.Submission.Cases, 2)
		hidden := codeQ.Code.Submission.Cases[1]
		assert.False(t, hidden.IsSample)
		assert.Equal(t, "wrong_answer", hidden.Status)
		assert.False(t, hidden.Passed)
		assert.Equal(t, "2 2\n", deref(hidden.Stdin), "recruiters see hidden input")
		assert.Equal(t, "4\n", deref(hidden.ExpectedOutput))
		assert.Equal(t, []any{}, d.Integrity.Events, "no M8 yet: an empty timeline")
		assert.Nil(t, d.Review.UpdatedAt)

		// A not-started module still lists its questions, unanswered.
		var od jsDetail
		c.json(http.MethodGet, "/api/v1/attempts/"+open.String(), nil, http.StatusOK, &od)
		assert.Equal(t, "not_started", od.Modules[1].Status)
		require.Len(t, od.Modules[1].Questions, 1)
		assert.False(t, od.Modules[1].Questions[0].Answered)
		assert.Nil(t, od.Modules[1].Questions[0].Code.Submission)

		// Rate them.
		var rv jsReview
		c.json(http.MethodPut, "/api/v1/attempts/"+mid.String()+"/review", map[string]any{"rating": 4, "notes": "Good, missed an edge case"}, http.StatusOK, &rv)
		assert.Equal(t, 4, *rv.Rating)
		require.NotNil(t, rv.ReviewedBy)
		assert.Equal(t, tenant.User.ID.UUID(), *rv.ReviewedBy)
		c.json(http.MethodPut, "/api/v1/attempts/"+low.String()+"/review", map[string]any{"rating": nil, "notes": "=HYPERLINK(\"x\")"}, http.StatusOK, &rv)
		assert.Nil(t, rv.Rating)
		c.do(http.MethodPut, "/api/v1/attempts/"+mid.String()+"/review", map[string]any{"rating": 6}, http.StatusUnprocessableEntity)
		c.do(http.MethodPut, "/api/v1/attempts/"+mid.String()+"/review", map[string]any{"notes": strings.Repeat("x", results.MaxNotes+1)}, http.StatusUnprocessableEntity)
		c.do(http.MethodPut, "/api/v1/attempts/"+uuid.NewString()+"/review", map[string]any{"rating": 2}, http.StatusNotFound)
		c.json(http.MethodGet, "/api/v1/attempts/"+mid.String()+"/review", nil, http.StatusOK, &rv)
		assert.Equal(t, "Good, missed an edge case", rv.Notes)

		c.json(http.MethodGet, "/api/v1/tests/"+s.test.ID.String()+"/results?sort=rating", nil, http.StatusOK, &list)
		assert.Equal(t, mid.UUID(), list.Items[0].AttemptID, "rated first")
		assert.Equal(t, 4, *list.Items[0].Rating)

		// The CSV has the list's rows, in the list's order, with the same scores.
		c.json(http.MethodGet, "/api/v1/tests/"+s.test.ID.String()+"/results", nil, http.StatusOK, &list)
		body, hdr := c.raw(http.MethodGet, "/api/v1/tests/"+s.test.ID.String()+"/export.csv", http.StatusOK)
		assert.Equal(t, "text/csv; charset=utf-8", hdr.Get("Content-Type"))
		assert.Contains(t, hdr.Get("Content-Disposition"), `filename="backend-hiring-results.csv"`)
		rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
		require.NoError(t, err)
		require.Len(t, rows, len(list.Items)+1)
		assert.Equal(t, "Candidate", rows[0][0])
		assert.Contains(t, rows[0], s.mcq.Module.Name+" (%)")
		for i, item := range list.Items {
			row := rows[i+1]
			assert.Equal(t, item.Candidate.Email, row[1])
			if item.TotalScore != nil {
				assert.Equal(t, formatScore(*item.TotalScore), row[5])
			} else {
				assert.Empty(t, row[5])
			}
		}
		assert.Equal(t, "'=Cy Formula", rows[3][0], "formula-looking names are escaped")
		assert.Equal(t, `'=HYPERLINK("x")`, rows[3][len(rows[3])-1])
		assert.Equal(t, "4", rows[2][len(rows[2])-2])
	})

	t.Run("a re-grade shows in the list and the detail", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, e.ids, "regrade")
		s := e.seed(t, tenant.Ctx)
		id := e.take(t, s, "Ann Lee", 2, execution.StatusAccepted, execution.StatusWrongAnswer)
		before, err := e.res.Attempt(s.ctx, id)
		require.NoError(t, err)
		sub := before.Modules[1].Questions[0].Code.Submission
		regraded, err := e.grades.Regrade(s.ctx, sub.ID)
		require.NoError(t, err)
		require.NoError(t, e.grades.GradeSubmission(s.ctx, &execution.FakeRunner{}, regraded.ID, regraded.Revision, time.Millisecond, false))

		after, err := e.res.Attempt(s.ctx, id)
		require.NoError(t, err)
		assert.Equal(t, 2, after.Modules[1].Questions[0].Code.Submission.Revision)
		assert.InDelta(t, 100, *after.TotalScore, 0.001)
		list, err := e.res.Results(s.ctx, s.test.ID, results.ResultsQuery{})
		require.NoError(t, err)
		require.Len(t, list.Items, 1)
		assert.InDelta(t, 100, *list.Items[0].TotalScore, 0.001)
	})

	t.Run("an unknown or another company's test is not found", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, e.ids, "nf").Ctx
		_, err := e.res.Results(ctx, tests.TestID(uuid.New()), results.ResultsQuery{})
		assert.True(t, apperr.Is(err, apperr.CodeNotFound), "%v", err)
		_, err = e.res.Attempt(ctx, runner.AttemptID(uuid.New()))
		assert.True(t, apperr.Is(err, apperr.CodeNotFound), "%v", err)
		c := recruiter{t: t, h: e.router, token: identitytest.NewTenant(t, e.ids, "nf2").AccessToken}
		c.do(http.MethodGet, "/api/v1/attempts/not-a-uuid", nil, http.StatusNotFound)
		c.do(http.MethodGet, "/api/v1/tests/not-a-uuid/export.csv", nil, http.StatusNotFound)
	})
}

// ---------- helpers ----------

func (e *env) seed(t *testing.T, ctx context.Context) seeded { //nolint:revive // t first
	t.Helper()
	mcq, err := e.lib.CreateModule(ctx, library.CreateModule{Type: library.ModuleMCQ, Name: "Quiz " + uuid.NewString()[:6]})
	require.NoError(t, err)
	var mcqQs []library.Question
	for _, sum := range []struct{ q, right, wrong string }{{"2 + 2?", "4", "5"}, {"3 + 3?", "6", "7"}} {
		q, err := e.lib.CreateQuestion(ctx, mcq.ID, library.QuestionInput{
			Body: ptr(sum.q), Options: &[]library.OptionInput{{Body: sum.wrong}, {Body: sum.right, IsCorrect: true}},
		})
		require.NoError(t, err)
		mcqQs = append(mcqQs, q)
	}
	prog, err := e.lib.CreateModule(ctx, library.CreateModule{Type: library.ModuleProgramming, Name: "Algorithms", TotalTimeSec: 1800})
	require.NoError(t, err)
	lang := python
	q, err := e.lib.CreateQuestion(ctx, prog.ID, library.QuestionInput{
		Body: ptr("Add two numbers"), ReferenceSource: ptr("print(sum(map(int, input().split())))"), ReferenceLanguageID: &lang,
	})
	require.NoError(t, err)
	_, err = e.lib.ReplaceTestCases(ctx, q.ID, library.ReplaceTestCases{Cases: []library.TestCaseInput{
		{Stdin: "1 2\n", ExpectedOutput: "3\n", IsSample: true, Weight: 1},
		{Stdin: "2 2\n", ExpectedOutput: "4\n", Weight: 1},
	}})
	require.NoError(t, err)
	q, err = e.lib.Verify(ctx, q.ID)
	require.NoError(t, err)
	require.NoError(t, e.lib.RunVerify(ctx, &execution.FakeRunner{}, q.ID, q.Revision, time.Millisecond, false))

	td, err := e.tests.CreateTest(ctx, tests.CreateTest{
		Name: "Backend hiring", DeadlineAt: time.Now().Add(7 * 24 * time.Hour).UTC().Truncate(time.Second),
		Modules: []tests.TestModuleInput{
			{ModuleID: mcq.ID.UUID(), TimeLimitSec: 600},
			{ModuleID: prog.ID.UUID(), AllowedLanguageIDs: &[]library.LanguageID{python}},
		},
	})
	require.NoError(t, err)
	td, err = e.tests.Publish(ctx, td.ID)
	require.NoError(t, err)
	return seeded{ctx: ctx, test: td, mcq: td.Modules[0], code: td.Modules[1], mcqQs: mcqQs, codeQ: q.ID}
}

// open invites name and opens their link, which creates the attempt.
func (e *env) open(t *testing.T, s seeded, name string) runner.AttemptID {
	t.Helper()
	email := strings.ToLower(strings.Trim(strings.Fields(name)[0], "=")) + "-" + uuid.NewString()[:6] + "@example.com"
	res, err := e.tests.Invite(s.ctx, s.test.ID, tests.Invite{Emails: name + " <" + email + ">"})
	require.NoError(t, err)
	require.Len(t, res.Invited, 1)
	require.NotNil(t, res.Invited[0].Link)
	token := strings.TrimPrefix(*res.Invited[0].Link, e.cfg.WebBaseURL+"/t/")
	sess, _, _, err := e.run.Open(context.Background(), token)
	require.NoError(t, err)
	return sess.Attempt.ID
}

// take has name complete the test: rightMCQ correct options (the rest
// wrong) and one code submit graded with the given case statuses.
func (e *env) take(t *testing.T, s seeded, name string, rightMCQ int, codeStatuses ...execution.Status) runner.AttemptID {
	t.Helper()
	id := e.open(t, s, name)
	run, err := e.run.StartModule(s.ctx, id, s.mcq.ID)
	require.NoError(t, err)
	for i, q := range run.Questions {
		opt := option(t, s, q.ID, i < rightMCQ)
		_, err := e.run.SaveAnswer(s.ctx, id, q.ID, runner.SaveAnswer{Response: runner.Response{OptionID: &opt}, TimeSpentSec: 12})
		require.NoError(t, err)
	}
	_, err = e.run.SubmitModule(s.ctx, id, s.mcq.ID)
	require.NoError(t, err)

	_, err = e.run.StartModule(s.ctx, id, s.code.ID)
	require.NoError(t, err)
	sub, err := e.run.SubmitCode(s.ctx, id, s.codeQ, runner.CodeRequest{LanguageID: python, Source: "print(sum(map(int, input().split())))"})
	require.NoError(t, err)
	fake := &execution.FakeRunner{Script: execution.Statuses(codeStatuses...)}
	require.NoError(t, e.grades.GradeSubmission(s.ctx, fake, sub.ID, sub.Revision, time.Millisecond, false))
	st, err := e.run.SubmitModule(s.ctx, id, s.code.ID)
	require.NoError(t, err)
	require.Equal(t, runner.AttemptFinished, st.Status)
	return id
}

func option(t *testing.T, s seeded, qid library.QuestionID, correct bool) uuid.UUID {
	t.Helper()
	for _, q := range s.mcqQs {
		if q.ID == qid {
			for _, o := range q.Options {
				if o.IsCorrect == correct {
					return o.ID
				}
			}
		}
	}
	t.Fatalf("no option for %s", qid)
	return uuid.Nil
}

// recruiter calls the router with a recruiter's Bearer token.
type recruiter struct {
	t     *testing.T
	h     http.Handler
	token string
}

func (r recruiter) raw(method, path string, want int) (string, http.Header) {
	r.t.Helper()
	return r.send(method, path, nil, want)
}

func (r recruiter) do(method, path string, body any, want int) string {
	r.t.Helper()
	out, _ := r.send(method, path, body, want)
	return out
}

func (r recruiter) json(method, path string, body any, want int, dst any) {
	r.t.Helper()
	out := r.do(method, path, body, want)
	require.NoError(r.t, json.Unmarshal([]byte(out), dst), out)
}

func (r recruiter) send(method, path string, body any, want int) (string, http.Header) {
	r.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(r.t, err)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, path, rd)
	req.Header.Set("Authorization", "Bearer "+r.token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	require.Equal(r.t, want, rec.Code, "%s %s: %s", method, path, rec.Body.String())
	return rec.Body.String(), rec.Header()
}

// JSON as the web app reads it (M3 and M4 ID types do not unmarshal).
type jsList struct {
	Test struct {
		Modules []struct {
			ID uuid.UUID `json:"id"`
		} `json:"modules"`
	} `json:"test"`
	Invited int `json:"invited"`
	Items   []struct {
		AttemptID uuid.UUID `json:"attempt_id"`
		Candidate struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"candidate"`
		TotalScore *float64 `json:"total_score"`
		Rating     *int     `json:"rating"`
		Modules    []struct {
			TestModuleID uuid.UUID `json:"test_module_id"`
			Status       string    `json:"status"`
		} `json:"modules"`
	} `json:"items"`
}

type jsCase struct {
	IsSample       bool    `json:"is_sample"`
	Status         string  `json:"status"`
	Passed         bool    `json:"passed"`
	Stdin          *string `json:"stdin"`
	ExpectedOutput *string `json:"expected_output"`
}

type jsDetail struct {
	Candidate struct {
		Name string `json:"name"`
	} `json:"candidate"`
	Modules []struct {
		TestModuleID uuid.UUID `json:"test_module_id"`
		Status       string    `json:"status"`
		TimeSpentSec int       `json:"time_spent_sec"`
		Questions    []struct {
			Answered bool `json:"answered"`
			Options  []struct {
				Correct  bool `json:"correct"`
				Selected bool `json:"selected"`
			} `json:"options"`
			Code *struct {
				Language   *string `json:"language"`
				Submission *struct {
					Status string   `json:"status"`
					Cases  []jsCase `json:"cases"`
				} `json:"submission"`
			} `json:"code"`
		} `json:"questions"`
	} `json:"modules"`
	Integrity struct {
		Events []any `json:"events"`
	} `json:"integrity"`
	Review jsReview `json:"review"`
}

type jsReview struct {
	Rating     *int       `json:"rating"`
	Notes      string     `json:"notes"`
	ReviewedBy *uuid.UUID `json:"reviewed_by"`
	UpdatedAt  *time.Time `json:"updated_at"`
}

func formatScore(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func ptr[T any](v T) *T { return &v }
