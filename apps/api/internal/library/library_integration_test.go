package library_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/identity/identitytest"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/platform/pgtest"
	"github.com/assessment-platform/api/internal/server"
)

// One Postgres for every M3 integration check; each subtest seeds its own
// companies, so they do not interfere.
func TestLibraryIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db := pgtest.Start(t)
	logger := platform.NewLogger(io.Discard, "error", false)
	jobs, err := platform.NewJobs(db, cfg, nil, logger)
	require.NoError(t, err)
	svc := library.NewService(library.NewRepository(db), jobs)
	ids := identitytest.Service(t, cfg, db)
	router, err := server.New(server.Deps{Config: cfg, DB: db, Jobs: jobs})
	require.NoError(t, err)

	t.Run("languages are seeded with their Judge0 IDs", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, ids, "langs")
		langs, err := svc.Languages(tenant.Ctx)
		require.NoError(t, err)
		judge0 := map[string]int{}
		for _, l := range langs {
			judge0[l.Slug] = l.Judge0ID
		}
		assert.Equal(t, map[string]int{"python": 71, "javascript": 63, "go": 60}, judge0)
	})

	t.Run("company isolation: modules", func(t *testing.T) {
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "module",
			Create: func(ctx context.Context) (string, error) {
				m, err := svc.CreateModule(ctx, library.CreateModule{Type: library.ModuleMCQ, Name: "Go basics"})
				return m.ID.String(), err
			},
			Read: func(ctx context.Context, id string) error {
				_, err := svc.GetModule(ctx, library.ModuleID(uuid.MustParse(id)))
				return err
			},
		})
	})

	t.Run("company isolation: questions, candidate and grading views", func(t *testing.T) {
		var moduleID library.ModuleID
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "question",
			Create: func(ctx context.Context) (string, error) {
				m, err := svc.CreateModule(ctx, library.CreateModule{Type: library.ModuleProgramming, Name: "Algorithms"})
				if err != nil {
					return "", err
				}
				moduleID = m.ID
				q, err := svc.CreateQuestion(ctx, m.ID, library.QuestionInput{Body: ptr("Sum two numbers")})
				return q.ID.String(), err
			},
			Read: func(ctx context.Context, id string) error {
				qid := library.QuestionID(uuid.MustParse(id))
				if _, err := svc.GetQuestion(ctx, qid); err != nil {
					return err
				}
				if _, err := svc.GradingView(ctx, qid); err != nil {
					return err
				}
				_, err := svc.CandidateView(ctx, moduleID)
				return err
			},
		})
	})

	t.Run("company isolation over HTTP", func(t *testing.T) {
		identitytest.AssertHTTPCompanyIsolation(t, cfg, db, router, identitytest.HTTPCase{
			Name: "module",
			Create: func(ctx context.Context) (string, error) {
				m, err := svc.CreateModule(ctx, library.CreateModule{Type: library.ModuleMCQ, Name: "HTTP"})
				return m.ID.String(), err
			},
			Path: func(id string) string { return "/api/v1/modules/" + id },
		})
	})

	t.Run("a 3-question programming module verifies, locks, refuses edits and copies", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "build").Ctx
		m, qs := programmingModule(t, svc, ctx, 3)

		// Not ready until every reference solution passes.
		err := svc.LockModule(ctx, m.ID)
		require.True(t, apperr.Is(err, apperr.CodeValidation), err)

		runner := &execution.FakeRunner{PendingPolls: 1}
		for _, q := range qs {
			v, err := svc.Verify(ctx, q.ID)
			require.NoError(t, err)
			assert.Equal(t, library.VerifyPending, v.Verification.Status)
			require.NoError(t, svc.RunVerify(ctx, runner, q.ID, v.Revision, time.Millisecond, false))
			got, err := svc.GetQuestion(ctx, q.ID)
			require.NoError(t, err)
			assert.Equal(t, library.VerifyPassed, got.Verification.Status)
			assert.NotNil(t, got.Verification.VerifiedAt)
			require.Len(t, got.Verification.Cases, 3)
		}
		sent := runner.Submitted()
		require.Len(t, sent, 3)
		assert.Equal(t, 71, sent[0].LanguageID, "Judge0 ID of Python")
		assert.Equal(t, 3*time.Second, sent[0].Limits.CPUTime, "question override")
		assert.Equal(t, execution.CompareExact, sent[0].Compare)
		assert.Equal(t, "1 2\n", sent[0].Cases[0].Stdin)

		require.NoError(t, svc.LockModule(ctx, m.ID))
		require.NoError(t, svc.LockModule(ctx, m.ID), "idempotent")

		_, err = svc.UpdateModule(ctx, m.ID, library.UpdateModule{Name: ptr("Renamed")})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)
		_, err = svc.UpdateQuestion(ctx, qs[0].ID, library.QuestionInput{Body: ptr("changed")})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)
		_, err = svc.ReplaceTestCases(ctx, qs[0].ID, library.ReplaceTestCases{})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)
		assert.True(t, apperr.Is(svc.DeleteQuestion(ctx, qs[0].ID), apperr.CodeConflict))
		_, err = svc.CreateQuestion(ctx, m.ID, library.QuestionInput{})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)

		cp, err := svc.CopyModule(ctx, m.ID)
		require.NoError(t, err)
		assert.Nil(t, cp.LockedAt)
		assert.Equal(t, "Copy of "+m.Name, cp.Name)
		assert.Equal(t, 3, cp.QuestionCount)
		require.NotNil(t, cp.CopiedFrom)
		copied, err := svc.ListQuestions(ctx, cp.ID)
		require.NoError(t, err)
		require.Len(t, copied, 3)
		assert.Len(t, copied[0].TestCases, 3)
		assert.Equal(t, library.VerifyPassed, copied[0].Verification.Status, "same content, still verified")
		_, err = svc.UpdateModule(ctx, cp.ID, library.UpdateModule{Name: ptr("Editable copy")})
		assert.NoError(t, err)
		require.NoError(t, svc.LockModule(ctx, cp.ID), "the copy is ready to publish too")
	})

	t.Run("verify runs as a River job in the worker", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "worker").Ctx
		_, qs := programmingModule(t, svc, ctx, 1)

		workers := platform.NewWorkers()
		library.RegisterWorkers(workers, library.NewService(library.NewRepository(db), nil), &execution.FakeRunner{})
		worker, err := platform.NewJobs(db, cfg, workers, logger)
		require.NoError(t, err)
		require.NoError(t, worker.Start(context.Background()))
		t.Cleanup(func() { _ = worker.Stop(context.Background()) })

		_, err = svc.Verify(ctx, qs[0].ID)
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			q, err := svc.GetQuestion(ctx, qs[0].ID)
			return err == nil && q.Verification.Status == library.VerifyPassed
		}, 20*time.Second, 100*time.Millisecond)
	})

	t.Run("verify outcomes: failed, stale, invalid, unavailable", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "outcomes").Ctx
		_, qs := programmingModule(t, svc, ctx, 1)
		id := qs[0].ID
		status := func() library.VerifyStatus {
			q, err := svc.GetQuestion(ctx, id)
			require.NoError(t, err)
			return q.Verification.Status
		}

		v, err := svc.Verify(ctx, id)
		require.NoError(t, err)
		wrong := &execution.FakeRunner{Script: execution.Statuses(execution.StatusAccepted, execution.StatusWrongAnswer)}
		require.NoError(t, svc.RunVerify(ctx, wrong, id, v.Revision, time.Millisecond, false))
		q, err := svc.GetQuestion(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, library.VerifyFailed, q.Verification.Status)
		assert.Nil(t, q.Verification.VerifiedAt)
		assert.Equal(t, "wrong_answer", q.Verification.Cases[1].Status)

		// An edit while a verify job waits makes its result stale.
		v, err = svc.Verify(ctx, id)
		require.NoError(t, err)
		_, err = svc.UpdateQuestion(ctx, id, library.QuestionInput{ReferenceSource: ptr("print(0)")})
		require.NoError(t, err)
		require.NoError(t, svc.RunVerify(ctx, &execution.FakeRunner{}, id, v.Revision, time.Millisecond, false))
		assert.Equal(t, library.VerifyUnverified, status())

		v, err = svc.Verify(ctx, id)
		require.NoError(t, err)
		bad := &execution.FakeRunner{SubmitErr: fmt.Errorf("%w: nope", execution.ErrInvalidRequest)}
		require.NoError(t, svc.RunVerify(ctx, bad, id, v.Revision, time.Millisecond, false))
		assert.Equal(t, library.VerifyError, status())

		v, err = svc.Verify(ctx, id)
		require.NoError(t, err)
		down := &execution.FakeRunner{SubmitErr: execution.ErrUnavailable}
		require.ErrorIs(t, svc.RunVerify(ctx, down, id, v.Revision, time.Millisecond, false), execution.ErrUnavailable)
		assert.Equal(t, library.VerifyPending, status(), "retried by River")
		require.ErrorIs(t, svc.RunVerify(ctx, down, id, v.Revision, time.Millisecond, true), execution.ErrUnavailable)
		assert.Equal(t, library.VerifyError, status(), "the final attempt records the error")
	})

	t.Run("candidate view never returns answers or hidden cases", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "candidate").Ctx
		pm, _ := programmingModule(t, svc, ctx, 1)
		view, err := svc.CandidateView(ctx, pm.ID)
		require.NoError(t, err)
		require.Len(t, view, 1)
		assert.Len(t, view[0].Samples, 1)
		assert.Equal(t, 2, view[0].HiddenCaseCount)
		assert.Equal(t, 3000, view[0].CPUTimeMs)
		raw, err := json.Marshal(view)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "HIDDEN", "hidden stdin or output")
		assert.NotContains(t, string(raw), "REFERENCE", "reference solution")

		mm, err := svc.CreateModule(ctx, library.CreateModule{Type: library.ModuleMCQ, Name: "Quiz"})
		require.NoError(t, err)
		q, err := svc.CreateQuestion(ctx, mm.ID, library.QuestionInput{
			Body: ptr("2 + 2?"), Explanation: ptr("EXPLAINED"),
			Options: &[]library.OptionInput{{Body: "3"}, {Body: "4", IsCorrect: true}},
		})
		require.NoError(t, err)
		mcq, err := svc.CandidateView(ctx, mm.ID)
		require.NoError(t, err)
		raw, err = json.Marshal(mcq)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "is_correct")
		assert.NotContains(t, string(raw), "EXPLAINED")
		assert.Equal(t, []string{"A", "B"}, []string{mcq[0].Options[0].Label, mcq[0].Options[1].Label})

		g, err := svc.GradingView(ctx, q.ID)
		require.NoError(t, err)
		assert.Equal(t, q.Options[1].ID, g.CorrectOptionID)
		assert.Equal(t, library.Points{Correct: 1}, g.Points)
	})

	t.Run("lock refuses an unready multiple-choice module", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "mcq").Ctx
		m, err := svc.CreateModule(ctx, library.CreateModule{Type: library.ModuleMCQ, Name: "Quiz"})
		require.NoError(t, err)
		q, err := svc.CreateQuestion(ctx, m.ID, library.QuestionInput{
			Body: ptr("Pick one"), Options: &[]library.OptionInput{{Body: "a"}, {Body: "b"}},
		})
		require.NoError(t, err)
		err = svc.LockModule(ctx, m.ID)
		var ae *apperr.Error
		require.ErrorAs(t, err, &ae)
		assert.Equal(t, apperr.CodeValidation, ae.Code)
		assert.Contains(t, ae.Fields["questions.1"], "exactly one correct")

		_, err = svc.UpdateQuestion(ctx, q.ID, library.QuestionInput{
			Options: &[]library.OptionInput{{Body: "a"}, {Body: "b", IsCorrect: true}},
		})
		require.NoError(t, err)
		require.NoError(t, svc.LockModule(ctx, m.ID))
	})

	t.Run("module list filters and pages", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "list").Ctx
		for i := range 3 {
			_, err := svc.CreateModule(ctx, library.CreateModule{
				Type: library.ModuleMCQ, Name: fmt.Sprintf("Quiz %d", i), Tags: []string{" Go ", "go", "SQL"},
			})
			require.NoError(t, err)
		}
		p, err := svc.CreateModule(ctx, library.CreateModule{Type: library.ModuleProgramming, Name: "Code"})
		require.NoError(t, err)

		page, err := svc.ListModules(ctx, library.ModuleList{Limit: 2})
		require.NoError(t, err)
		require.Len(t, page.Items, 2)
		assert.Equal(t, p.ID, page.Items[0].ID, "newest first")
		require.NotNil(t, page.NextCursor)
		next, err := svc.ListModules(ctx, library.ModuleList{Limit: 2, Cursor: page.NextCursor})
		require.NoError(t, err)
		assert.Len(t, next.Items, 2)
		assert.Nil(t, next.NextCursor)

		byTag, err := svc.ListModules(ctx, library.ModuleList{Tag: "go"})
		require.NoError(t, err)
		assert.Len(t, byTag.Items, 3)
		assert.Equal(t, []string{"go", "sql"}, byTag.Items[0].Tags)
		byType, err := svc.ListModules(ctx, library.ModuleList{Type: library.ModuleProgramming})
		require.NoError(t, err)
		assert.Len(t, byType.Items, 1)
		byName, err := svc.ListModules(ctx, library.ModuleList{Query: "quiz 1"})
		require.NoError(t, err)
		assert.Len(t, byName.Items, 1)

		require.NoError(t, svc.ArchiveModule(ctx, p.ID))
		all, err := svc.ListModules(ctx, library.ModuleList{})
		require.NoError(t, err)
		assert.Len(t, all.Items, 3, "archived modules are hidden")
		withArchived, err := svc.ListModules(ctx, library.ModuleList{IncludeArchived: true})
		require.NoError(t, err)
		assert.Len(t, withArchived.Items, 4)
	})

	t.Run("HTTP: build, verify, lock refuses edits with 409", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, ids, "http")
		call := func(method, path, body string) *httptest.ResponseRecorder {
			req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tenant.AccessToken)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			return rec
		}
		var mod struct{ ID string }
		rec := call(http.MethodPost, "/api/v1/modules", `{"type":"programming","name":"Arrays","tags":["go"]}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &mod))

		var q struct{ ID string }
		rec = call(http.MethodPost, "/api/v1/modules/"+mod.ID+"/questions",
			`{"body":"Echo","reference_source":"print(input())","reference_language_id":1}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &q))

		rec = call(http.MethodPut, "/api/v1/questions/"+q.ID+"/test-cases",
			`{"cases":[{"stdin":"a","expected_output":"a","is_sample":true},{"stdin":"b","expected_output":"b","weight":4}]}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"max_score":5`)

		rec = call(http.MethodPost, "/api/v1/questions/"+q.ID+"/verify", "")
		require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"status":"pending"`)

		rec = call(http.MethodPatch, "/api/v1/questions/"+q.ID, `{"max_score":3}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "programming max score comes from weights")

		rec = call(http.MethodGet, "/api/v1/languages", "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"judge0_id":71`)

		mid := library.ModuleID(uuid.MustParse(mod.ID))
		_, err := db.Exec(context.Background(), "UPDATE modules SET locked_at = now() WHERE id = $1", mid.UUID())
		require.NoError(t, err)
		rec = call(http.MethodPatch, "/api/v1/modules/"+mod.ID, `{"name":"x"}`)
		assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		rec = call(http.MethodPost, "/api/v1/modules/"+mod.ID+"/copy", "")
		assert.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		rec = call(http.MethodDelete, "/api/v1/modules/"+mod.ID, "")
		assert.Equal(t, http.StatusNoContent, rec.Code)
		rec = call(http.MethodGet, "/api/v1/modules/not-a-uuid", "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

// programmingModule builds a module of n Python questions, each with one
// sample and two hidden cases, a 3 s CPU override and exact comparison.
func programmingModule(t *testing.T, svc *library.Service, ctx context.Context, n int) (library.Module, []library.Question) { //nolint:revive // t first
	t.Helper()
	m, err := svc.CreateModule(ctx, library.CreateModule{
		Type: library.ModuleProgramming, Name: "Algorithms " + uuid.NewString()[:6], Complexity: library.ComplexityMedium,
	})
	require.NoError(t, err)
	python := library.LanguageID(1)
	exact := library.CompareExact
	qs := make([]library.Question, n)
	for i := range n {
		q, err := svc.CreateQuestion(ctx, m.ID, library.QuestionInput{
			Body:                ptr(fmt.Sprintf("Question %d: add two numbers", i+1)),
			StarterCode:         &map[string]string{"python": "a, b = map(int, input().split())\n"},
			ReferenceSource:     ptr("# REFERENCE\na, b = map(int, input().split())\nprint(a + b)\n"),
			ReferenceLanguageID: &python,
			CompareMode:         &exact,
			CPUTimeMs:           ptr(3000),
		})
		require.NoError(t, err)
		q, err = svc.ReplaceTestCases(ctx, q.ID, library.ReplaceTestCases{Cases: []library.TestCaseInput{
			{Stdin: "1 2\n", ExpectedOutput: "3\n", IsSample: true},
			{Stdin: "HIDDEN 1\n", ExpectedOutput: "HIDDEN-OUT 1\n", Weight: 2},
			{Stdin: "HIDDEN 2\n", ExpectedOutput: "HIDDEN-OUT 2\n", Weight: 3},
		}})
		require.NoError(t, err)
		assert.InDelta(t, 6, q.MaxScore, 0.001)
		qs[i] = q
	}
	return m, qs
}

func ptr[T any](v T) *T { return &v }
