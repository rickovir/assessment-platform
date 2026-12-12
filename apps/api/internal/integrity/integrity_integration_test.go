package integrity_test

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

	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/identity/identitytest"
	"github.com/assessment-platform/api/internal/integrity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/platform/pgtest"
	"github.com/assessment-platform/api/internal/runner"
	"github.com/assessment-platform/api/internal/server"
	"github.com/assessment-platform/api/internal/tests"
)

type env struct {
	cfg   platform.Config
	lib   *library.Service
	tests *tests.Service
	run   *runner.Service
	svc   *integrity.Service
	ids   *identity.Service
	web   *httptest.Server
}

// seeded is a published test with one MCQ module of two questions.
type seeded struct {
	ctx  context.Context
	test tests.TestDetail
	mod  tests.TestModule
}

func TestIntegrityIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db := pgtest.Start(t)
	logger := platform.NewLogger(io.Discard, "error", false)
	jobs, err := platform.NewJobs(db, cfg, nil, logger)
	require.NoError(t, err)
	e := &env{cfg: cfg}
	e.lib = library.NewService(library.NewRepository(db), jobs)
	e.tests = tests.NewService(tests.NewRepository(db), e.lib, jobs, server.TestOptions(cfg))
	grades := grading.NewService(grading.NewRepository(db), e.lib, jobs)
	e.run = server.NewRunner(cfg, db, e.lib, e.tests, grades, jobs)
	e.svc = integrity.NewService(integrity.NewRepository(db), e.run)
	e.ids = identitytest.Service(t, cfg, db)
	router, err := server.New(server.Deps{Config: cfg, DB: db, Jobs: jobs})
	require.NoError(t, err)
	e.web = httptest.NewServer(router)
	t.Cleanup(e.web.Close)

	t.Run("company isolation: timeline", func(t *testing.T) {
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "integrity timeline",
			Create: func(ctx context.Context) (string, error) {
				s := e.seed(t, ctx)
				id, _ := e.open(t, s)
				_, err := e.svc.Record(ctx, id, batch(event(integrity.TabHidden, time.Now())))
				return id.String(), err
			},
			Read: func(ctx context.Context, id string) error {
				// Writing is checked too: B cannot add events to A's attempt.
				aid := runner.AttemptID(uuid.MustParse(id))
				if _, err := e.svc.Record(ctx, aid, batch(event(integrity.Paste, time.Now()))); err != nil {
					return err
				}
				_, err := e.svc.ForAttempt(ctx, aid)
				return err
			},
		})
	})

	t.Run("flag counts stay in the company", func(t *testing.T) {
		a := identitytest.NewTenant(t, e.ids, "flags-a")
		b := identitytest.NewTenant(t, e.ids, "flags-b")
		id, _ := e.open(t, e.seed(t, a.Ctx))
		_, err := e.svc.Record(a.Ctx, id, batch(event(integrity.TabHidden, time.Now()), event(integrity.WindowBlur, time.Now())))
		require.NoError(t, err)
		got, err := e.svc.FlagCounts(a.Ctx, []runner.AttemptID{id})
		require.NoError(t, err)
		assert.Equal(t, 2, got[id])
		got, err = e.svc.FlagCounts(b.Ctx, []runner.AttemptID{id})
		require.NoError(t, err)
		assert.Empty(t, got)
		_, err = e.svc.FlagCounts(context.Background(), []runner.AttemptID{id})
		assert.True(t, apperr.Is(err, apperr.CodeUnauthorized), "%v", err)
	})

	t.Run("record: dedupe by client id, clamp the clock, drop unknown questions", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, e.ids, "record")
		s := e.seed(t, tenant.Ctx)
		id, _ := e.open(t, s)
		mod, err := e.run.StartModule(s.ctx, id, s.mod.ID)
		require.NoError(t, err)
		shown := mod.Questions[0].ID.UUID()

		early := event(integrity.Paste, time.Now().Add(-24*time.Hour)) // before the attempt began
		early.QuestionID = &shown
		late := event(integrity.TabHidden, time.Now().Add(24*time.Hour)) // in the future
		stray := event(integrity.WindowBlur, time.Now())
		other := uuid.New()
		stray.QuestionID = &other // a question this attempt never showed

		got, err := e.svc.Record(s.ctx, id, batch(early, late, stray))
		require.NoError(t, err)
		assert.Equal(t, 3, got.Recorded)
		got, err = e.svc.Record(s.ctx, id, batch(early, late, stray)) // a retry after a lost connection
		require.NoError(t, err)
		assert.Equal(t, 0, got.Recorded)

		events, err := e.svc.ForAttempt(s.ctx, id)
		require.NoError(t, err)
		require.Len(t, events, 3)
		a, err := e.run.Attempt(s.ctx, id)
		require.NoError(t, err)
		assert.Equal(t, integrity.Paste, events[0].Type, "oldest first")
		assert.True(t, events[0].OccurredAt.Equal(a.StartedAt), "clamped to the start: %v", events[0].OccurredAt)
		require.NotNil(t, events[0].QuestionID)
		assert.Equal(t, shown, events[0].QuestionID.UUID())
		assert.Equal(t, 12, *events[0].PasteLength)
		assert.Equal(t, integrity.WindowBlur, events[1].Type)
		assert.Nil(t, events[1].QuestionID, "unknown question dropped")
		assert.Equal(t, integrity.TabHidden, events[2].Type)
		assert.False(t, events[2].OccurredAt.After(time.Now()), "clamped to now")
	})

	t.Run("record: validation", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, e.ids, "validate")
		id, _ := e.open(t, e.seed(t, tenant.Ctx))
		bad := event(integrity.Paste, time.Now())
		bad.PasteLength = nil
		_, err := e.svc.Record(tenant.Ctx, id, batch(event(integrity.TabHidden, time.Now()), bad))
		var ae *apperr.Error
		require.ErrorAs(t, err, &ae)
		assert.Equal(t, apperr.CodeValidation, ae.Code)
		assert.Contains(t, ae.Fields, "events.1.paste_length")
		n, err := e.svc.FlagCounts(tenant.Ctx, []runner.AttemptID{id})
		require.NoError(t, err)
		assert.Zero(t, n[id], "a refused batch stores nothing")
	})

	t.Run("record: finished long ago is a conflict, just finished is taken", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, e.ids, "finished")
		id, _ := e.open(t, e.seed(t, tenant.Ctx))
		_, err := e.run.Finish(tenant.Ctx, id)
		require.NoError(t, err)
		_, err = e.svc.Record(tenant.Ctx, id, batch(event(integrity.TabHidden, time.Now())))
		require.NoError(t, err, "the last flush as the candidate leaves")

		later := integrity.NewService(integrity.NewRepository(db), e.run,
			integrity.WithClock(func() time.Time { return time.Now().Add(integrity.FinishGrace + time.Minute) }))
		_, err = later.Record(tenant.Ctx, id, batch(event(integrity.TabHidden, time.Now())))
		assert.True(t, apperr.Is(err, apperr.CodeConflict), "%v", err)
	})

	t.Run("done when: events appear on the candidate detail in order and flag counts match", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, e.ids, "done")
		s := e.seed(t, tenant.Ctx)
		quiet, _ := e.open(t, s) // no events: flag count 0
		id, token := e.open(t, s)
		c := e.candidate(t, token)

		// Without the cookie the path is unauthorized.
		anon := e.client(t)
		anon.do(t, http.MethodPost, "/c/integrity-events", batch(event(integrity.TabHidden, time.Now())), http.StatusUnauthorized)

		var run struct {
			Questions []struct {
				ID uuid.UUID `json:"id"`
			} `json:"questions"`
		}
		c.decode(t, c.do(t, http.MethodPost, "/c/modules/"+s.mod.ID.String()+"/start", nil, http.StatusOK), &run)
		require.NotEmpty(t, run.Questions)
		q := run.Questions[0].ID

		// Times inside the attempt, so the server keeps them as sent.
		a, err := e.run.Attempt(s.ctx, id)
		require.NoError(t, err)
		time.Sleep(20 * time.Millisecond)
		first := event(integrity.TabHidden, a.StartedAt.Add(5*time.Millisecond))
		first.QuestionID = &q
		second := event(integrity.Paste, a.StartedAt.Add(10*time.Millisecond))
		second.QuestionID = &q
		third := event(integrity.WindowBlur, a.StartedAt.Add(15*time.Millisecond))
		// Sent out of order, in two batches, one of them twice.
		var rec integrity.Recorded
		c.decode(t, c.do(t, http.MethodPost, "/c/integrity-events", batch(third, first), http.StatusOK), &rec)
		assert.Equal(t, 2, rec.Recorded)
		c.decode(t, c.do(t, http.MethodPost, "/c/integrity-events", batch(second, first), http.StatusOK), &rec)
		assert.Equal(t, 1, rec.Recorded)
		c.do(t, http.MethodPost, "/c/integrity-events", map[string]any{"events": []any{}}, http.StatusUnprocessableEntity)

		r := recruiterClient{t: t, base: e.web.URL + "/api/v1", token: tenant.AccessToken}
		var detail struct {
			Integrity struct {
				FlagCount int `json:"flag_count"`
				Events    []struct {
					Type        string     `json:"type"`
					QuestionID  *uuid.UUID `json:"question_id"`
					PasteLength *int       `json:"paste_length"`
				} `json:"events"`
			} `json:"integrity"`
		}
		r.json(http.MethodGet, "/attempts/"+id.String(), &detail)
		require.Len(t, detail.Integrity.Events, 3)
		assert.Equal(t, []string{"tab_hidden", "paste", "window_blur"},
			[]string{detail.Integrity.Events[0].Type, detail.Integrity.Events[1].Type, detail.Integrity.Events[2].Type})
		require.NotNil(t, detail.Integrity.Events[1].QuestionID)
		assert.Equal(t, q, *detail.Integrity.Events[1].QuestionID)
		assert.Equal(t, 12, *detail.Integrity.Events[1].PasteLength)
		assert.Equal(t, 3, detail.Integrity.FlagCount)

		var list struct {
			Items []struct {
				AttemptID uuid.UUID `json:"attempt_id"`
				FlagCount int       `json:"flag_count"`
			} `json:"items"`
		}
		r.json(http.MethodGet, "/tests/"+s.test.ID.String()+"/results", &list)
		flags := map[uuid.UUID]int{}
		for _, it := range list.Items {
			flags[it.AttemptID] = it.FlagCount
		}
		assert.Equal(t, map[uuid.UUID]int{id.UUID(): 3, quiet.UUID(): 0}, flags, "the list matches each timeline")
	})
}

func (e *env) seed(t *testing.T, ctx context.Context) seeded { //nolint:revive // t first
	t.Helper()
	mod, err := e.lib.CreateModule(ctx, library.CreateModule{Type: library.ModuleMCQ, Name: "Quiz " + uuid.NewString()[:6]})
	require.NoError(t, err)
	for _, q := range []string{"2 + 2?", "3 + 3?"} {
		_, err := e.lib.CreateQuestion(ctx, mod.ID, library.QuestionInput{
			Body: ptr(q), Options: &[]library.OptionInput{{Body: "4"}, {Body: "6", IsCorrect: true}},
		})
		require.NoError(t, err)
	}
	td, err := e.tests.CreateTest(ctx, tests.CreateTest{
		Name: "Backend hiring", DeadlineAt: time.Now().Add(7 * 24 * time.Hour).UTC().Truncate(time.Second),
		Modules: []tests.TestModuleInput{{ModuleID: mod.ID.UUID(), TimeLimitSec: 600}},
	})
	require.NoError(t, err)
	td, err = e.tests.Publish(ctx, td.ID)
	require.NoError(t, err)
	return seeded{ctx: ctx, test: td, mod: td.Modules[0]}
}

// open invites a candidate and opens their link; it returns the attempt and
// the link token.
func (e *env) open(t *testing.T, s seeded) (runner.AttemptID, string) {
	t.Helper()
	email := "cand-" + uuid.NewString()[:8] + "@example.com"
	res, err := e.tests.Invite(s.ctx, s.test.ID, tests.Invite{Emails: "Ann Lee <" + email + ">"})
	require.NoError(t, err)
	require.Len(t, res.Invited, 1)
	require.NotNil(t, res.Invited[0].Link)
	token := strings.TrimPrefix(*res.Invited[0].Link, e.cfg.WebBaseURL+"/t/")
	sess, _, _, err := e.run.Open(context.Background(), token)
	require.NoError(t, err)
	return sess.Attempt.ID, token
}

func event(typ integrity.EventType, at time.Time) integrity.NewEvent {
	e := integrity.NewEvent{ClientID: uuid.New(), Type: typ, OccurredAt: at}
	if typ == integrity.Paste {
		e.PasteLength = ptr(12)
	}
	return e
}

func batch(events ...integrity.NewEvent) integrity.RecordBatch {
	return integrity.RecordBatch{Events: events}
}

// client is a candidate's browser: it keeps the attempt cookie.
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
	c.do(t, http.MethodGet, "/c/"+token, nil, http.StatusOK)
	return c
}

func (c *client) do(t *testing.T, method, path string, body any, want int) string {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+path, rd)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	require.NoError(t, err)
	out, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Equal(t, want, res.StatusCode, "%s %s: %s", method, path, out)
	return string(out)
}

func (c *client) decode(t *testing.T, body string, dst any) {
	t.Helper()
	require.NoError(t, json.Unmarshal([]byte(body), dst), body)
}

// recruiterClient calls the API with a recruiter's Bearer token.
type recruiterClient struct {
	t     *testing.T
	base  string
	token string
}

func (r recruiterClient) json(method, path string, dst any) {
	r.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, r.base+path, nil)
	require.NoError(r.t, err)
	req.Header.Set("Authorization", "Bearer "+r.token)
	res, err := http.DefaultClient.Do(req)
	require.NoError(r.t, err)
	out, err := io.ReadAll(res.Body)
	require.NoError(r.t, err)
	require.NoError(r.t, res.Body.Close())
	require.Equal(r.t, http.StatusOK, res.StatusCode, "%s %s: %s", method, path, out)
	require.NoError(r.t, json.Unmarshal(out, dst), string(out))
}

func ptr[T any](v T) *T { return &v }
