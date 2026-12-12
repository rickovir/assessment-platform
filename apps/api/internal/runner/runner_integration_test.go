package runner_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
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
	"github.com/assessment-platform/api/internal/runner"
	"github.com/assessment-platform/api/internal/server"
	"github.com/assessment-platform/api/internal/tests"
)

const python = library.LanguageID(1)

// env is one Postgres and the services of M3 to M6 on it.
type env struct {
	cfg    platform.Config
	db     *platform.DB
	lib    *library.Service
	tests  *tests.Service
	grades *grading.Service
	run    *runner.Service
	ids    *identity.Service
	web    *httptest.Server
}

// seeded is a published test of one MCQ module (two questions, correct
// answers "4" and "6") and one programming module, with one invitation.
type seeded struct {
	ctx      context.Context
	test     tests.TestDetail
	token    string
	invite   tests.Invitation
	mcq      tests.TestModule
	code     tests.TestModule
	mcqQs    []library.Question
	codeQ    library.QuestionID
	deadline time.Time
}

func TestRunnerIntegration(t *testing.T) {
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
	e.ids = identitytest.Service(t, cfg, db)
	router, err := server.New(server.Deps{Config: cfg, DB: db, Jobs: jobs})
	require.NoError(t, err)
	e.web = httptest.NewServer(router)
	t.Cleanup(e.web.Close)

	t.Run("company isolation: attempts", func(t *testing.T) {
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "attempt",
			Create: func(ctx context.Context) (string, error) {
				s := e.seed(t, ctx, false)
				sess, _, _, err := e.run.Open(context.Background(), s.token)
				if err != nil {
					return "", err
				}
				return sess.Attempt.ID.String(), nil
			},
			Read: func(ctx context.Context, id string) error {
				_, err := e.run.Attempt(ctx, runner.AttemptID(uuid.MustParse(id)))
				return err
			},
		})
	})

	t.Run("company isolation: a candidate reaches only their own attempt", func(t *testing.T) {
		a := e.seed(t, identitytest.NewTenant(t, e.ids, "cand-a").Ctx, false)
		b := e.seed(t, identitytest.NewTenant(t, e.ids, "cand-b").Ctx, false)
		ca, cb := e.candidate(t, a.token), e.candidate(t, b.token)

		ca.do(t, http.MethodPost, "/c/modules/"+a.code.ID.String()+"/start", nil, http.StatusOK)
		var sub jsSub
		ca.decode(t, ca.do(t, http.MethodPost, "/c/questions/"+a.codeQ.String()+"/submit-code",
			map[string]any{"language_id": python, "source": "print(3)"}, http.StatusAccepted), &sub)

		// B's cookie is scoped to company B: A's submission and module are not found.
		cb.do(t, http.MethodGet, "/c/submissions/"+sub.ID.String(), nil, http.StatusNotFound)
		cb.do(t, http.MethodGet, "/c/modules/"+a.code.ID.String(), nil, http.StatusNotFound)
		cb.do(t, http.MethodPut, "/c/answers/"+a.codeQ.String(), map[string]any{"response": map[string]any{}}, http.StatusNotFound)
		// A recruiter of B cannot list A's attempts either.
		bCtx := identity.WithCompany(context.Background(), identity.CompanyID(uuid.New()))
		got, err := e.run.ForTest(bCtx, a.test.ID)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("no cookie, or a forged one, is unauthorized", func(t *testing.T) {
		anon := e.client(t)
		anon.do(t, http.MethodGet, "/c/attempt", nil, http.StatusUnauthorized)
		anon.do(t, http.MethodPost, "/c/finish", nil, http.StatusUnauthorized)
		req, err := http.NewRequest(http.MethodGet, e.web.URL+"/api/v1/c/attempt", nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: runner.SessionCookie, Value: "AAAA.BBBB"})
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		_ = res.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
		anon.do(t, http.MethodGet, "/c/not-a-real-token", nil, http.StatusNotFound)
	})

	t.Run("done when 1: a candidate completes an MCQ and a code module", func(t *testing.T) {
		s := e.seed(t, identitytest.NewTenant(t, e.ids, "e2e").Ctx, true)
		c := e.candidate(t, s.token)

		inv, err := e.tests.GetInvitation(s.ctx, s.invite.ID)
		require.NoError(t, err)
		assert.Equal(t, tests.InvitationStarted, inv.Status, "opening the link starts the invitation")

		var st jsState
		c.decode(t, c.do(t, http.MethodGet, "/c/attempt", nil, http.StatusOK), &st)
		require.Len(t, st.Modules, 2)
		assert.True(t, st.Modules[0].CanStart)
		assert.False(t, st.Modules[1].CanStart, "sequential: the code module waits for the MCQ one")
		c.do(t, http.MethodPost, "/c/modules/"+s.code.ID.String()+"/start", nil, http.StatusConflict)

		var run jsRun
		c.decode(t, c.do(t, http.MethodPost, "/c/modules/"+s.mcq.ID.String()+"/start", nil, http.StatusOK), &run)
		require.Len(t, run.Questions, 2)
		require.NotNil(t, run.Module.DeadlineAt)
		assert.WithinDuration(t, time.Now().Add(10*time.Minute), *run.Module.DeadlineAt, 5*time.Second)
		for _, q := range run.Questions {
			assert.NotEmpty(t, q.Options)
			c.do(t, http.MethodPut, "/c/answers/"+q.ID.String(), map[string]any{
				"response": map[string]any{"option_id": correctOption(t, s, q.ID)}, "time_spent_sec": 12,
			}, http.StatusOK)
		}
		c.do(t, http.MethodPost, "/c/modules/"+s.code.ID.String()+"/start", nil, http.StatusConflict) // one module at a time
		c.decode(t, c.do(t, http.MethodPost, "/c/modules/"+s.mcq.ID.String()+"/submit", nil, http.StatusOK), &st)
		assert.Equal(t, "submitted", st.Modules[0].State)
		assert.Equal(t, "in_progress", st.Status)
		c.do(t, http.MethodPut, "/c/answers/"+run.Questions[0].ID.String(),
			map[string]any{"response": map[string]any{}}, http.StatusConflict) // submitted modules are closed

		c.decode(t, c.do(t, http.MethodPost, "/c/modules/"+s.code.ID.String()+"/start", nil, http.StatusOK), &run)
		require.Len(t, run.Questions, 1)
		q := run.Questions[0]
		assert.Equal(t, 1, q.HiddenCaseCount)
		require.Len(t, q.Samples, 1)
		require.Len(t, run.Languages, 1, "only the module's allowed language")
		assert.Equal(t, int(python), run.Languages[0].ID)

		var sub jsSub
		c.decode(t, c.do(t, http.MethodPost, "/c/questions/"+q.ID.String()+"/run",
			map[string]any{"language_id": python, "source": "print(3)"}, http.StatusAccepted), &sub)
		assert.Equal(t, "run", sub.Kind)
		c.do(t, http.MethodPost, "/c/questions/"+q.ID.String()+"/run",
			map[string]any{"language_id": python, "source": "print(3)"}, http.StatusTooManyRequests) // 5 s apart
		c.decode(t, c.do(t, http.MethodPost, "/c/questions/"+q.ID.String()+"/submit-code",
			map[string]any{"language_id": python, "source": "print(sum(map(int, input().split())))"}, http.StatusAccepted), &sub)
		assert.Equal(t, "queued", sub.Status)

		// The worker grades it (fake runner: every case passes); the runner polls.
		e.gradeID(t, s.ctx, sub.ID)
		var polled jsSub
		c.decode(t, c.do(t, http.MethodGet, "/c/submissions/"+sub.ID.String(), nil, http.StatusOK), &polled)
		assert.Equal(t, "graded", polled.Status)
		require.Len(t, polled.Cases, 2)
		for _, cs := range polled.Cases {
			if !cs.IsSample {
				assert.Empty(t, cs.Stdout, "hidden case output stays hidden")
			}
		}

		c.decode(t, c.do(t, http.MethodPost, "/c/modules/"+s.code.ID.String()+"/submit", nil, http.StatusOK), &st)
		assert.Equal(t, "finished", st.Status, "the last module finishes the test")
		require.NotNil(t, st.FinishedAt)

		inv, err = e.tests.GetInvitation(s.ctx, s.invite.ID)
		require.NoError(t, err)
		assert.Equal(t, tests.InvitationCompleted, inv.Status)

		rec, err := e.run.Attempt(s.ctx, runner.AttemptID(st.ID))
		require.NoError(t, err)
		require.Len(t, rec.Modules, 2)
		assert.Equal(t, runner.FinishAllSubmitted, *rec.FinishReason)
		assert.InDelta(t, 100, *rec.TotalScore, 0.001)
		assert.True(t, *rec.Passed)
		assert.InDelta(t, 2, *rec.Modules[0].Earned, 0.001)
		require.Len(t, rec.Modules[0].Answers, 2)
		assert.Equal(t, 12, rec.Modules[0].Answers[0].TimeSpentSec)

		list, err := e.run.ForTest(s.ctx, s.test.ID)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, runner.AttemptID(st.ID), list[0].ID)

		c.do(t, http.MethodPost, "/c/finish", nil, http.StatusOK) // finishing again is harmless
	})

	t.Run("done when 2: a refresh resumes with the same deadline and answers", func(t *testing.T) {
		s := e.seed(t, identitytest.NewTenant(t, e.ids, "refresh").Ctx, false)
		c := e.candidate(t, s.token)
		var first jsRun
		c.decode(t, c.do(t, http.MethodPost, "/c/modules/"+s.mcq.ID.String()+"/start", nil, http.StatusOK), &first)
		opt := first.Questions[1].Options[0].ID
		c.do(t, http.MethodPut, "/c/answers/"+first.Questions[1].ID.String(),
			map[string]any{"response": map[string]any{"option_id": opt}, "time_spent_sec": 30}, http.StatusOK)

		// A new browser tab: open the link again, start again, read the module.
		c2 := e.candidate(t, s.token)
		var again, read jsRun
		c2.decode(t, c2.do(t, http.MethodPost, "/c/modules/"+s.mcq.ID.String()+"/start", nil, http.StatusOK), &again)
		c2.decode(t, c2.do(t, http.MethodGet, "/c/modules/"+s.mcq.ID.String(), nil, http.StatusOK), &read)
		for _, r := range []jsRun{again, read} {
			assert.True(t, first.Module.DeadlineAt.Equal(*r.Module.DeadlineAt), "same deadline")
			assert.Equal(t, ids(first.Questions), ids(r.Questions), "same question order")
			require.Len(t, r.Answers, 1)
			assert.Equal(t, first.Questions[1].ID, r.Answers[0].QuestionID)
			assert.Equal(t, opt, *r.Answers[0].Response.OptionID)
			assert.Equal(t, 30, r.Answers[0].TimeSpentSec)
		}
		// A smaller time spent never lowers what was saved.
		var saved jsAnswer
		c2.decode(t, c2.do(t, http.MethodPut, "/c/answers/"+first.Questions[1].ID.String(),
			map[string]any{"response": map[string]any{"option_id": opt}, "time_spent_sec": 5}, http.StatusOK), &saved)
		assert.Equal(t, 30, saved.TimeSpentSec)
	})

	t.Run("done when 3: an answer sent after the deadline is rejected", func(t *testing.T) {
		s := e.seed(t, identitytest.NewTenant(t, e.ids, "late").Ctx, false)
		c := e.candidate(t, s.token)
		var run jsRun
		c.decode(t, c.do(t, http.MethodPost, "/c/modules/"+s.mcq.ID.String()+"/start", nil, http.StatusOK), &run)
		q := run.Questions[0].ID.String()
		answer := map[string]any{"response": map[string]any{"option_id": run.Questions[0].Options[0].ID}}

		// Within the 5 s grace the save still counts.
		e.moveDeadline(t, s.mcq.ID, -2*time.Second)
		c.do(t, http.MethodPut, "/c/answers/"+q, answer, http.StatusOK)

		e.moveDeadline(t, s.mcq.ID, -6*time.Second)
		body := c.do(t, http.MethodPut, "/c/answers/"+q, answer, http.StatusConflict)
		assert.Contains(t, body, "time is up")
		c.do(t, http.MethodPost, "/c/questions/"+q+"/submit-code",
			map[string]any{"language_id": python, "source": "x"}, http.StatusConflict)

		// The refused save submitted the module automatically.
		var st jsState
		c.decode(t, c.do(t, http.MethodGet, "/c/attempt", nil, http.StatusOK), &st)
		assert.Equal(t, "submitted", st.Modules[0].State)
		rec, err := e.run.Attempt(s.ctx, runner.AttemptID(st.ID))
		require.NoError(t, err)
		require.Len(t, rec.Modules, 1)
		assert.Equal(t, runner.SubmitTimeUp, *rec.Modules[0].SubmitReason)
		c.do(t, http.MethodGet, "/c/modules/"+s.mcq.ID.String(), nil, http.StatusConflict)
	})

	t.Run("finalize_attempt submits an expired module without any request", func(t *testing.T) {
		s := e.seed(t, identitytest.NewTenant(t, e.ids, "job").Ctx, false)
		sess, _, _, err := e.run.Open(context.Background(), s.token)
		require.NoError(t, err)
		_, err = e.run.StartModule(s.ctx, sess.Attempt.ID, s.mcq.ID)
		require.NoError(t, err)

		e.moveDeadline(t, s.mcq.ID, -10*time.Second)
		require.NoError(t, e.run.Finalize(s.ctx, sess.Attempt.ID))
		rec, err := e.run.Attempt(s.ctx, sess.Attempt.ID)
		require.NoError(t, err)
		assert.Equal(t, runner.AttemptInProgress, rec.Status, "the code module is still to do")
		assert.Equal(t, runner.SubmitTimeUp, *rec.Modules[0].SubmitReason)

		// After the test's deadline the job finishes the attempt; the module
		// never started scores nothing and the invitation is completed.
		late := runnerAt(e, s.deadline.Add(time.Minute))
		require.NoError(t, late.Finalize(s.ctx, sess.Attempt.ID))
		rec, err = e.run.Attempt(s.ctx, sess.Attempt.ID)
		require.NoError(t, err)
		assert.Equal(t, runner.AttemptFinished, rec.Status)
		assert.Equal(t, runner.FinishDeadline, *rec.FinishReason)
		require.Len(t, rec.Modules, 2)
		assert.Equal(t, runner.SubmitNotStarted, *rec.Modules[1].SubmitReason)
		assert.Nil(t, rec.Modules[1].StartedAt)
		assert.InDelta(t, 0, *rec.Modules[1].Score, 0.001)
		inv, err := e.tests.GetInvitation(s.ctx, s.invite.ID)
		require.NoError(t, err)
		assert.Equal(t, tests.InvitationCompleted, inv.Status)
		require.NoError(t, late.Finalize(s.ctx, sess.Attempt.ID), "idempotent")
	})

	t.Run("a submit still grading at module submit counts when graded and re-graded", func(t *testing.T) {
		s := e.seed(t, identitytest.NewTenant(t, e.ids, "pending").Ctx, false)
		sess, _, _, err := e.run.Open(context.Background(), s.token)
		require.NoError(t, err)
		id := sess.Attempt.ID
		_, err = e.run.StartModule(s.ctx, id, s.code.ID)
		require.NoError(t, err)
		code := runner.CodeRequest{LanguageID: python, Source: "print(3)"}
		old, err := e.run.SubmitCode(s.ctx, id, s.codeQ, code)
		require.NoError(t, err)
		sub, err := e.run.SubmitCode(s.ctx, id, s.codeQ, code)
		require.NoError(t, err)
		_, err = e.run.Finish(s.ctx, id)
		require.NoError(t, err)

		rec, err := e.run.Attempt(s.ctx, id)
		require.NoError(t, err)
		assert.InDelta(t, 0, *modOf(t, rec, s.code.ID).Earned, 0.001, "pending counts as nothing for now")
		assert.Nil(t, modOf(t, rec, s.code.ID).Answers[0].Score)
		assert.False(t, *rec.Passed)

		e.grade(t, s.ctx, old) // an older submit does not count
		rec, err = e.run.Attempt(s.ctx, id)
		require.NoError(t, err)
		assert.Nil(t, modOf(t, rec, s.code.ID).Answers[0].Score)

		e.grade(t, s.ctx, sub) // ScoreRecorder updates the module and the total
		rec, err = e.run.Attempt(s.ctx, id)
		require.NoError(t, err)
		assert.InDelta(t, 2, *modOf(t, rec, s.code.ID).Earned, 0.001)
		assert.InDelta(t, 100, *modOf(t, rec, s.code.ID).Score, 0.001)
		assert.InDelta(t, 2, *rec.TotalEarned, 0.001)
		assert.InDelta(t, 4, *rec.TotalPossible, 0.001, "the MCQ module was never started: 0 of 2")
		assert.InDelta(t, 50, *rec.TotalScore, 0.001)

		// A recruiter re-grade reports the same result again: nothing changes.
		again, err := e.grades.Regrade(s.ctx, sub.ID)
		require.NoError(t, err)
		e.grade(t, s.ctx, again)
		rec2, err := e.run.Attempt(s.ctx, id)
		require.NoError(t, err)
		assert.Equal(t, rec.TotalScore, rec2.TotalScore)
	})

	t.Run("answers are checked against the question", func(t *testing.T) {
		s := e.seed(t, identitytest.NewTenant(t, e.ids, "checks").Ctx, false)
		c := e.candidate(t, s.token)
		var run jsRun
		c.decode(t, c.do(t, http.MethodPost, "/c/modules/"+s.mcq.ID.String()+"/start", nil, http.StatusOK), &run)
		q := run.Questions[0].ID.String()
		c.do(t, http.MethodPut, "/c/answers/"+q, map[string]any{"response": map[string]any{"option_id": uuid.New()}}, http.StatusUnprocessableEntity)
		c.do(t, http.MethodPut, "/c/answers/"+q, map[string]any{"response": map[string]any{"source": "x"}}, http.StatusUnprocessableEntity)
		c.do(t, http.MethodPut, "/c/answers/"+q, map[string]any{"response": map[string]any{}, "time_spent_sec": -1}, http.StatusUnprocessableEntity)
		c.do(t, http.MethodPut, "/c/answers/"+uuid.NewString(), map[string]any{"response": map[string]any{}}, http.StatusNotFound)
		c.do(t, http.MethodPost, "/c/questions/"+q+"/run", map[string]any{"language_id": python, "source": "x"}, http.StatusUnprocessableEntity)
		c.do(t, http.MethodPut, "/c/answers/"+q, map[string]any{"response": map[string]any{}}, http.StatusTooManyRequests) // 2 per second, burst 4
		time.Sleep(600 * time.Millisecond)
		c.do(t, http.MethodPut, "/c/answers/"+q, map[string]any{"response": map[string]any{}}, http.StatusOK) // blank is fine
		c.do(t, http.MethodPost, "/c/finish", nil, http.StatusOK)

		// Nothing can be started or written after finishing.
		c.do(t, http.MethodPost, "/c/modules/"+s.code.ID.String()+"/start", nil, http.StatusConflict)
		time.Sleep(600 * time.Millisecond)
		c.do(t, http.MethodPut, "/c/answers/"+q, map[string]any{"response": map[string]any{}}, http.StatusConflict)
	})

	t.Run("a language the module does not allow is refused", func(t *testing.T) {
		s := e.seed(t, identitytest.NewTenant(t, e.ids, "lang").Ctx, false)
		c := e.candidate(t, s.token)
		c.do(t, http.MethodPost, "/c/modules/"+s.code.ID.String()+"/start", nil, http.StatusOK)
		body := c.do(t, http.MethodPost, "/c/questions/"+s.codeQ.String()+"/submit-code",
			map[string]any{"language_id": 2, "source": "console.log(3)"}, http.StatusUnprocessableEntity)
		assert.Contains(t, body, "not allowed")
	})

	t.Run("Idempotency-Key replays a write instead of repeating it", func(t *testing.T) {
		s := e.seed(t, identitytest.NewTenant(t, e.ids, "idem").Ctx, false)
		c := e.candidate(t, s.token)
		c.do(t, http.MethodPost, "/c/modules/"+s.code.ID.String()+"/start", nil, http.StatusOK)
		key := uuid.NewString()
		body := map[string]any{"language_id": python, "source": "print(3)"}
		first, code1, _ := c.doKey(t, http.MethodPost, "/c/questions/"+s.codeQ.String()+"/run", key, body)
		require.Equal(t, http.StatusAccepted, code1, first)
		// A retry within 5 s would be rate-limited; with the same key it is replayed.
		second, code2, header := c.doKey(t, http.MethodPost, "/c/questions/"+s.codeQ.String()+"/run", key, body)
		require.Equal(t, http.StatusAccepted, code2, second)
		assert.Equal(t, "true", header.Get("Idempotent-Replayed"))
		assert.JSONEq(t, first, second)
		var n int
		require.NoError(t, db.QueryRow(context.Background(), "SELECT count(*) FROM code_submissions WHERE company_id = $1",
			mustCompany(t, s.ctx)).Scan(&n))
		assert.Equal(t, 1, n, "one run, not two")
	})

	t.Run("modules of a test are open one at a time and capped by the test deadline", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, e.ids, "cap").Ctx
		s := e.seedWith(t, ctx, false, time.Now().Add(3*time.Minute))
		sess, _, _, err := e.run.Open(context.Background(), s.token)
		require.NoError(t, err)
		run, err := e.run.StartModule(ctx, sess.Attempt.ID, s.mcq.ID)
		require.NoError(t, err)
		assert.WithinDuration(t, s.deadline, *run.Module.DeadlineAt, time.Second, "10 minutes would pass the test deadline")
		_, err = e.run.StartModule(ctx, sess.Attempt.ID, s.code.ID)
		assert.True(t, apperr.Is(err, apperr.CodeConflict), "got %v", err)
	})
}

// ---------- helpers ----------

func (e *env) seed(t *testing.T, ctx context.Context, sequential bool) seeded { //nolint:revive // t first
	t.Helper()
	return e.seedWith(t, ctx, sequential, time.Now().Add(7*24*time.Hour).UTC().Truncate(time.Second))
}

func (e *env) seedWith(t *testing.T, ctx context.Context, sequential bool, deadline time.Time) seeded { //nolint:revive // t first
	t.Helper()
	deadline = deadline.UTC().Truncate(time.Second)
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
		Name: "Backend hiring", Intro: "Two parts", DeadlineAt: deadline, Sequential: sequential,
		Modules: []tests.TestModuleInput{
			{ModuleID: mcq.ID.UUID(), TimeLimitSec: 600},
			{ModuleID: prog.ID.UUID(), AllowedLanguageIDs: &[]library.LanguageID{python}},
		},
	})
	require.NoError(t, err)
	td, err = e.tests.Publish(ctx, td.ID)
	require.NoError(t, err)
	res, err := e.tests.Invite(ctx, td.ID, tests.Invite{Emails: "Ann Lee <ann-" + uuid.NewString()[:6] + "@example.com>"})
	require.NoError(t, err)
	require.Len(t, res.Invited, 1)
	inv := res.Invited[0]
	require.NotNil(t, inv.Link)
	return seeded{
		ctx: ctx, test: td, token: strings.TrimPrefix(*inv.Link, e.cfg.WebBaseURL+"/t/"), invite: inv,
		mcq: td.Modules[0], code: td.Modules[1], mcqQs: mcqQs, codeQ: q.ID, deadline: deadline,
	}
}

func correctOption(t *testing.T, s seeded, qid uuid.UUID) uuid.UUID {
	t.Helper()
	for _, q := range s.mcqQs {
		if q.ID.UUID() == qid {
			for _, o := range q.Options {
				if o.IsCorrect {
					return o.ID
				}
			}
		}
	}
	t.Fatalf("no correct option for %s", qid)
	return uuid.Nil
}

// moveDeadline puts the open module attempt's deadline d from now.
func (e *env) moveDeadline(t *testing.T, tm tests.TestModuleID, d time.Duration) {
	t.Helper()
	tag, err := e.db.Exec(context.Background(),
		"UPDATE module_attempts SET deadline_at = now() + make_interval(secs => $2) WHERE test_module_id = $1 AND submitted_at IS NULL",
		tm.UUID(), d.Seconds())
	require.NoError(t, err)
	require.Equal(t, int64(1), tag.RowsAffected())
}

func (e *env) grade(t *testing.T, ctx context.Context, s grading.Submission) { //nolint:revive // t first
	t.Helper()
	require.NoError(t, e.grades.GradeSubmission(ctx, &execution.FakeRunner{}, s.ID, s.Revision, time.Millisecond, false))
}

func (e *env) gradeID(t *testing.T, ctx context.Context, id uuid.UUID) { //nolint:revive // t first
	t.Helper()
	sub, err := e.grades.Get(ctx, grading.SubmissionID(id))
	require.NoError(t, err)
	e.grade(t, ctx, sub)
}

// JSON as the web app reads it (M3 and M4 ID types do not unmarshal).
type jsSlot struct {
	ID         uuid.UUID  `json:"id"`
	State      string     `json:"state"`
	CanStart   bool       `json:"can_start"`
	DeadlineAt *time.Time `json:"deadline_at"`
}

type jsState struct {
	ID         uuid.UUID  `json:"id"`
	Status     string     `json:"status"`
	FinishedAt *time.Time `json:"finished_at"`
	Modules    []jsSlot   `json:"modules"`
}

type jsQuestion struct {
	ID      uuid.UUID `json:"id"`
	Options []struct {
		ID uuid.UUID `json:"id"`
	} `json:"options"`
	Samples         []any `json:"samples"`
	HiddenCaseCount int   `json:"hidden_case_count"`
}

type jsAnswer struct {
	QuestionID uuid.UUID `json:"question_id"`
	Response   struct {
		OptionID *uuid.UUID `json:"option_id"`
	} `json:"response"`
	TimeSpentSec int `json:"time_spent_sec"`
}

type jsRun struct {
	Module    jsSlot       `json:"module"`
	Questions []jsQuestion `json:"questions"`
	Answers   []jsAnswer   `json:"answers"`
	Languages []struct {
		ID int `json:"id"`
	} `json:"languages"`
}

type jsSub struct {
	ID     uuid.UUID `json:"id"`
	Kind   string    `json:"kind"`
	Status string    `json:"status"`
	Cases  []struct {
		IsSample bool   `json:"is_sample"`
		Stdout   string `json:"stdout"`
	} `json:"cases"`
}

type jsSession struct {
	Test struct {
		Name string `json:"name"`
	} `json:"test"`
	Candidate struct {
		Name string `json:"name"`
	} `json:"candidate"`
}

// runnerAt is a runner service whose clock reads at.
func runnerAt(e *env, at time.Time) *runner.Service {
	svc := runner.NewService(runner.NewRepository(e.db), e.lib, e.tests, e.grades, nil, runner.Options{InvitationKey: e.cfg.InvitationKey})
	svc.SetClock(func() time.Time { return at })
	return svc
}

func modOf(t *testing.T, rec runner.AttemptRecord, tm tests.TestModuleID) runner.ModuleRecord {
	t.Helper()
	for _, m := range rec.Modules {
		if m.TestModuleID == tm {
			return m
		}
	}
	t.Fatalf("no module attempt for %s", tm)
	return runner.ModuleRecord{}
}

func mustCompany(t *testing.T, ctx context.Context) uuid.UUID { //nolint:revive // t first
	t.Helper()
	cid, err := identity.CompanyFromContext(ctx)
	require.NoError(t, err)
	return cid.UUID()
}

func ids(qs []jsQuestion) []uuid.UUID {
	out := make([]uuid.UUID, len(qs))
	for i, q := range qs {
		out[i] = q.ID
	}
	return out
}

// client is a browser: it keeps the attempt cookie between calls.
type client struct {
	base string
	http *http.Client
}

func (e *env) client(t *testing.T) *client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &client{base: e.web.URL + "/api/v1", http: &http.Client{Jar: jar}}
}

// candidate opens the link, as the landing page does, and keeps the cookie.
func (e *env) candidate(t *testing.T, token string) *client {
	t.Helper()
	c := e.client(t)
	var sess jsSession
	c.decode(t, c.do(t, http.MethodGet, "/c/"+token, nil, http.StatusOK), &sess)
	require.Equal(t, "Backend hiring", sess.Test.Name)
	require.Equal(t, "Ann Lee", sess.Candidate.Name)
	return c
}

func (c *client) do(t *testing.T, method, path string, body any, want int) string {
	t.Helper()
	out, code, _ := c.doKey(t, method, path, "", body)
	require.Equal(t, want, code, "%s %s: %s", method, path, out)
	return out
}

func (c *client) doKey(t *testing.T, method, path, key string, body any) (string, int, http.Header) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set(runner.IdempotencyHeader, key)
	}
	res, err := c.http.Do(req)
	require.NoError(t, err)
	out, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	return string(out), res.StatusCode, res.Header
}

func (c *client) decode(t *testing.T, body string, dst any) {
	t.Helper()
	require.NoError(t, json.Unmarshal([]byte(body), dst), body)
}

func ptr[T any](v T) *T { return &v }
