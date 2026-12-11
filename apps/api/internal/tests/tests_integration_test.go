package tests_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
	"github.com/assessment-platform/api/internal/tests"
)

// One Postgres for every M4 integration check; each subtest seeds its own
// companies, so they do not interfere. Email goes to a recording mailer.
func TestTestsIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db := pgtest.Start(t)
	logger := platform.NewLogger(io.Discard, "error", false)
	jobs, err := platform.NewJobs(db, cfg, nil, logger)
	require.NoError(t, err)
	lib := library.NewService(library.NewRepository(db), jobs)
	opts := server.TestOptions(cfg)
	svc := tests.NewService(tests.NewRepository(db), lib, jobs, opts)
	ids := identitytest.Service(t, cfg, db)
	router, err := server.New(server.Deps{Config: cfg, DB: db, Jobs: jobs})
	require.NoError(t, err)
	week := time.Now().Add(7 * 24 * time.Hour).UTC().Truncate(time.Second)

	// openTest builds and publishes a test of one ready multiple-choice module.
	openTest := func(t *testing.T, ctx context.Context) tests.TestDetail { //nolint:revive // t first
		t.Helper()
		m := mcqModule(t, lib, ctx)
		td, err := svc.CreateTest(ctx, tests.CreateTest{
			Name: "Backend hiring", DeadlineAt: week, Modules: []tests.TestModuleInput{{ModuleID: m.ID.UUID()}},
		})
		require.NoError(t, err)
		td, err = svc.Publish(ctx, td.ID)
		require.NoError(t, err)
		require.Equal(t, tests.StatusOpen, td.Status)
		return td
	}

	t.Run("company isolation: tests and the test reader", func(t *testing.T) {
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "test",
			Create: func(ctx context.Context) (string, error) {
				td, err := svc.CreateTest(ctx, tests.CreateTest{Name: "Isolated", DeadlineAt: week})
				return td.ID.String(), err
			},
			Read: func(ctx context.Context, id string) error {
				tid := tests.TestID(uuid.MustParse(id))
				if _, err := svc.GetTest(ctx, tid); err != nil {
					return err
				}
				_, err := svc.Test(ctx, tid)
				return err
			},
		})
	})

	t.Run("company isolation: invitations and progress", func(t *testing.T) {
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "invitation",
			Create: func(ctx context.Context) (string, error) {
				td := openTest(t, ctx)
				res, err := svc.Invite(ctx, td.ID, tests.Invite{Emails: "iso@example.com"})
				if err != nil {
					return "", err
				}
				return res.Invited[0].ID.String(), nil
			},
			Read: func(ctx context.Context, id string) error {
				iid := tests.InvitationID(uuid.MustParse(id))
				if _, err := svc.GetInvitation(ctx, iid); err != nil {
					return err
				}
				if _, err := svc.Resend(ctx, iid); err != nil {
					return err
				}
				return svc.MarkStarted(ctx, iid)
			},
		})
	})

	t.Run("company isolation over HTTP", func(t *testing.T) {
		identitytest.AssertHTTPCompanyIsolation(t, cfg, db, router, identitytest.HTTPCase{
			Name: "test",
			Create: func(ctx context.Context) (string, error) {
				td, err := svc.CreateTest(ctx, tests.CreateTest{Name: "HTTP", DeadlineAt: week})
				return td.ID.String(), err
			},
			Path: func(id string) string { return "/api/v1/tests/" + id },
		})
	})

	t.Run("another company's module is refused", func(t *testing.T) {
		a := identitytest.NewTenant(t, ids, "mod-a").Ctx
		b := identitytest.NewTenant(t, ids, "mod-b").Ctx
		theirs := mcqModule(t, lib, b)
		_, err := svc.CreateTest(a, tests.CreateTest{
			Name: "Borrowing", DeadlineAt: week, Modules: []tests.TestModuleInput{{ModuleID: theirs.ID.UUID()}},
		})
		var ae *apperr.Error
		require.ErrorAs(t, err, &ae)
		assert.Equal(t, apperr.CodeValidation, ae.Code)
		assert.Equal(t, "module not found", ae.Fields["modules.1.module_id"])
	})

	t.Run("done when 1: publishing locks the test's modules", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "publish").Ctx
		mcq := mcqModule(t, lib, ctx)
		prog, qid := programmingModule(t, lib, ctx)
		td, err := svc.CreateTest(ctx, tests.CreateTest{
			Name: "Full stack", Intro: "Two parts", DeadlineAt: week, Sequential: true,
			Modules: []tests.TestModuleInput{
				{ModuleID: mcq.ID.UUID(), TimeLimitSec: 600, PassingGrade: ptr(70.0)},
				{ModuleID: prog.ID.UUID()},
			},
		})
		require.NoError(t, err)
		assert.Equal(t, tests.StatusDraft, td.Status)
		require.Len(t, td.Modules, 2)
		assert.Equal(t, 600, td.Modules[0].TimeLimitSec)
		assert.InDelta(t, 70, td.Modules[0].PassingGrade, 0.001)
		assert.Empty(t, td.Modules[0].AllowedLanguageIDs, "multiple choice takes no languages")
		assert.Equal(t, prog.TotalTimeSec, td.Modules[1].TimeLimitSec, "defaults to the module's total time")
		assert.InDelta(t, 50, td.Modules[1].PassingGrade, 0.001)
		assert.Equal(t, []library.LanguageID{1, 2, 3}, td.Modules[1].AllowedLanguageIDs, "every enabled language")
		assert.Equal(t, "Algorithms", td.Modules[1].Module.Name)

		_, err = svc.Publish(ctx, td.ID)
		var ae *apperr.Error
		require.ErrorAs(t, err, &ae)
		assert.Equal(t, apperr.CodeValidation, ae.Code)
		assert.Equal(t, "the reference solution has not passed Verify", ae.Fields["modules.2.questions.1"])
		got, err := svc.GetTest(ctx, td.ID)
		require.NoError(t, err)
		assert.Equal(t, tests.StatusDraft, got.Status, "a failed publish leaves a draft")

		q, err := lib.Verify(ctx, qid)
		require.NoError(t, err)
		require.NoError(t, lib.RunVerify(ctx, &execution.FakeRunner{}, qid, q.Revision, time.Millisecond, false))

		td, err = svc.Publish(ctx, td.ID)
		require.NoError(t, err)
		assert.Equal(t, tests.StatusOpen, td.Status)
		assert.NotNil(t, td.PublishedAt)
		for _, m := range td.Modules {
			assert.NotNil(t, m.Module.LockedAt, "module %s is locked", m.Module.Name)
		}
		again, err := svc.Publish(ctx, td.ID)
		require.NoError(t, err, "publishing again is a no-op")
		assert.Equal(t, td.PublishedAt, again.PublishedAt)

		cfgView, err := svc.Test(ctx, td.ID)
		require.NoError(t, err)
		assert.True(t, cfgView.Sequential)
		require.Len(t, cfgView.Modules, 2)
		assert.Equal(t, mcq.ID, cfgView.Modules[0].ModuleID)
		assert.Equal(t, 600, cfgView.Modules[0].TimeLimitSec)
		assert.Equal(t, td.Modules[1].ID, cfgView.Modules[1].ID)
	})

	t.Run("done when 2: 20 pasted emails each get a working link", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "invite").Ctx
		td := openTest(t, ctx)
		emails := make([]string, 20)
		for i := range emails {
			emails[i] = fmt.Sprintf("Candidate%02d@Example.com", i)
		}
		res, err := svc.Invite(ctx, td.ID, tests.Invite{Emails: strings.Join(emails, ",\n")})
		require.NoError(t, err)
		require.Len(t, res.Invited, 20)
		assert.Empty(t, res.Skipped)
		assert.Equal(t, "candidate00@example.com", res.Invited[0].Candidate.Email, "lower-cased")
		assert.Equal(t, tests.InvitationPending, res.Invited[0].Status)

		mailer := &recordingMailer{}
		workers := platform.NewWorkers()
		tests.RegisterWorkers(workers, tests.NewService(tests.NewRepository(db), lib, nil, opts), mailer)
		library.RegisterWorkers(workers, lib, &execution.FakeRunner{})
		worker, err := platform.NewJobs(db, cfg, workers, logger)
		require.NoError(t, err)
		require.NoError(t, worker.Start(context.Background()))
		t.Cleanup(func() { _ = worker.Stop(context.Background()) })

		require.Eventually(t, func() bool {
			page, err := svc.ListInvitations(ctx, td.ID, tests.InvitationList{Status: tests.InvitationSent})
			return err == nil && len(page.Items) == 20
		}, 30*time.Second, 100*time.Millisecond)

		// The worker also sends jobs other subtests queued; count this test's.
		byEmail := map[string]platform.Message{}
		for _, m := range mailer.Messages() {
			if strings.HasPrefix(m.To, "candidate") {
				_, dup := byEmail[m.To]
				assert.False(t, dup, "one email to %s", m.To)
				byEmail[m.To] = m
			}
		}
		assert.Len(t, byEmail, 20)
		for _, inv := range res.Invited {
			msg, ok := byEmail[inv.Candidate.Email]
			require.True(t, ok, "email to %s", inv.Candidate.Email)
			assert.Equal(t, "Invitation: Backend hiring", msg.Subject)
			require.NotNil(t, inv.Link)
			assert.Contains(t, msg.Text, *inv.Link)
			assert.True(t, strings.HasPrefix(*inv.Link, cfg.WebBaseURL+"/t/"))

			resolved, err := svc.ByToken(context.Background(), strings.TrimPrefix(*inv.Link, cfg.WebBaseURL+"/t/"))
			require.NoError(t, err, "the link works without a company in context")
			assert.Equal(t, inv.ID, resolved.ID)
			assert.Equal(t, td.ID, resolved.TestID)
			assert.Equal(t, inv.Candidate.Email, resolved.CandidateEmail)
			assert.Equal(t, "Backend hiring", resolved.TestName)
		}
		got, err := svc.GetTest(ctx, td.ID)
		require.NoError(t, err)
		assert.Equal(t, 20, got.Invitations[tests.InvitationSent])
		assert.Equal(t, 20, got.InvitationCount)

	})

	t.Run("done when 3: a link stops working after the deadline", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "deadline").Ctx
		td := openTest(t, ctx)
		res, err := svc.Invite(ctx, td.ID, tests.Invite{Emails: "late@example.com"})
		require.NoError(t, err)
		token := strings.TrimPrefix(*res.Invited[0].Link, cfg.WebBaseURL+"/t/")
		_, err = svc.ByToken(context.Background(), token)
		require.NoError(t, err)

		_, err = db.Exec(context.Background(), "UPDATE tests SET deadline_at = now() - interval '1 minute' WHERE id = $1", td.ID.UUID())
		require.NoError(t, err)
		_, err = svc.ByToken(context.Background(), token)
		assert.True(t, apperr.Is(err, apperr.CodeForbidden), err)
		assert.ErrorContains(t, err, "this test closed on")

		got, err := svc.GetTest(ctx, td.ID)
		require.NoError(t, err)
		assert.Equal(t, tests.StatusClosed, got.Status)
		closed, err := svc.ListTests(ctx, tests.TestList{Status: tests.StatusClosed})
		require.NoError(t, err)
		require.Len(t, closed.Items, 1)
		assert.Equal(t, tests.StatusClosed, closed.Items[0].Status)
		open, err := svc.ListTests(ctx, tests.TestList{Status: tests.StatusOpen})
		require.NoError(t, err)
		assert.Empty(t, open.Items)

		_, err = svc.Invite(ctx, td.ID, tests.Invite{Emails: "later@example.com"})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)
		_, err = svc.Resend(ctx, res.Invited[0].ID)
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)

		// Moving the deadline reopens the test, with the same link.
		reopened, err := svc.UpdateTest(ctx, td.ID, tests.UpdateTest{DeadlineAt: &week})
		require.NoError(t, err)
		assert.Equal(t, tests.StatusOpen, reopened.Status)
		_, err = svc.ByToken(context.Background(), token)
		assert.NoError(t, err)

		_, err = svc.ByToken(context.Background(), "not-a-token")
		assert.True(t, apperr.Is(err, apperr.CodeNotFound), err)
		_, err = svc.ByToken(context.Background(), strings.Repeat("A", 43))
		assert.True(t, apperr.Is(err, apperr.CodeNotFound), err)
	})

	t.Run("status rules: drafts, published tests and invitations", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "rules").Ctx
		m := mcqModule(t, lib, ctx)
		draft, err := svc.CreateTest(ctx, tests.CreateTest{Name: "Draft", DeadlineAt: week})
		require.NoError(t, err)
		_, err = svc.Invite(ctx, draft.ID, tests.Invite{Emails: "a@example.com"})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), "no invitations before publishing: %v", err)
		_, err = svc.Publish(ctx, draft.ID)
		var ae *apperr.Error
		require.ErrorAs(t, err, &ae)
		assert.Equal(t, "add at least one module", ae.Fields["modules"])

		_, err = svc.CreateTest(ctx, tests.CreateTest{Name: " ", DeadlineAt: time.Now().Add(-time.Hour)})
		require.ErrorAs(t, err, &ae)
		assert.Contains(t, ae.Fields, "name")
		assert.Equal(t, "must be in the future", ae.Fields["deadline_at"])

		_, err = svc.SetModules(ctx, draft.ID, tests.SetModules{Modules: []tests.TestModuleInput{
			{ModuleID: m.ID.UUID(), TimeLimitSec: 10, PassingGrade: ptr(120.0), AllowedLanguageIDs: &[]library.LanguageID{1}},
			{ModuleID: m.ID.UUID()},
		}})
		require.ErrorAs(t, err, &ae)
		assert.Contains(t, ae.Fields, "modules.1.time_limit_sec")
		assert.Contains(t, ae.Fields, "modules.1.passing_grade")
		assert.Contains(t, ae.Fields, "modules.1.allowed_language_ids")
		assert.Equal(t, "module is already in the test", ae.Fields["modules.2.module_id"])

		require.NoError(t, svc.DeleteTest(ctx, draft.ID))
		_, err = svc.GetTest(ctx, draft.ID)
		assert.True(t, apperr.Is(err, apperr.CodeNotFound), err)

		td := openTest(t, ctx)
		_, err = svc.SetModules(ctx, td.ID, tests.SetModules{})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)
		_, err = svc.UpdateTest(ctx, td.ID, tests.UpdateTest{Sequential: ptr(true)})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)
		assert.True(t, apperr.Is(svc.DeleteTest(ctx, td.ID), apperr.CodeConflict))
		renamed, err := svc.UpdateTest(ctx, td.ID, tests.UpdateTest{Name: ptr("Renamed"), Intro: ptr("Welcome")})
		require.NoError(t, err)
		assert.Equal(t, "Renamed", renamed.Name)

		res, err := svc.Invite(ctx, td.ID, tests.Invite{
			Emails: "ann@example.com, bad-address",
			CSV:    "email,name\nANN@example.com,Ann\nbob@example.com,Bob Lee\n",
		})
		require.NoError(t, err)
		require.Len(t, res.Invited, 2)
		assert.Equal(t, "Bob Lee", res.Invited[1].Candidate.Name)
		assert.ElementsMatch(t, []tests.Skipped{
			{Email: "bad-address", Reason: "not a valid email address"},
			{Email: "ann@example.com", Reason: "listed more than once"},
		}, res.Skipped)

		again, err := svc.Invite(ctx, td.ID, tests.Invite{Emails: "bob@example.com"})
		require.NoError(t, err)
		assert.Empty(t, again.Invited)
		assert.Equal(t, []tests.Skipped{{Email: "bob@example.com", Reason: "already invited to this test"}}, again.Skipped)

		resent, err := svc.Resend(ctx, res.Invited[0].ID)
		require.NoError(t, err)
		assert.Equal(t, *res.Invited[0].Link, *resent.Link, "resend keeps the link")

		// Progress from M5 is idempotent and never moves back.
		id := res.Invited[0].ID
		require.NoError(t, svc.MarkStarted(ctx, id))
		require.NoError(t, svc.MarkStarted(ctx, id))
		require.NoError(t, svc.MarkCompleted(ctx, id))
		require.NoError(t, svc.MarkStarted(ctx, id))
		inv, err := svc.GetInvitation(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, tests.InvitationCompleted, inv.Status)
		assert.NotNil(t, inv.StartedAt)
		assert.NotNil(t, inv.CompletedAt)
		_, err = svc.Resend(ctx, id)
		assert.True(t, apperr.Is(err, apperr.CodeConflict), "no resend after finishing: %v", err)
		assert.True(t, apperr.Is(svc.MarkStarted(ctx, tests.InvitationID(uuid.New())), apperr.CodeNotFound))
	})

	t.Run("a mail failure is recorded and retried", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "mailfail").Ctx
		td := openTest(t, ctx)
		res, err := svc.Invite(ctx, td.ID, tests.Invite{Emails: "flaky@example.com"})
		require.NoError(t, err)
		id := res.Invited[0].ID

		err = svc.SendInvitation(ctx, &recordingMailer{fail: errors.New("smtp 451 try later")}, id)
		require.Error(t, err, "returned so River retries")
		inv, err := svc.GetInvitation(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, tests.InvitationPending, inv.Status)
		require.NotNil(t, inv.LastError)
		assert.Contains(t, *inv.LastError, "smtp 451")

		ok := &recordingMailer{}
		require.NoError(t, svc.SendInvitation(ctx, ok, id))
		inv, err = svc.GetInvitation(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, tests.InvitationSent, inv.Status)
		assert.Nil(t, inv.LastError, "cleared on success")
		assert.Equal(t, 1, inv.SendCount)
		assert.Len(t, ok.Messages(), 1)
	})

	t.Run("a link made under another key is replaced on resend", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "rekey").Ctx
		td := openTest(t, ctx)
		res, err := svc.Invite(ctx, td.ID, tests.Invite{Emails: "rotate@example.com"})
		require.NoError(t, err)
		oldLink := *res.Invited[0].Link

		rotated := tests.NewService(tests.NewRepository(db), lib, jobs,
			tests.Options{WebBaseURL: cfg.WebBaseURL, InvitationKey: []byte(strings.Repeat("n", 32))})
		inv, err := rotated.GetInvitation(ctx, res.Invited[0].ID)
		require.NoError(t, err)
		assert.Nil(t, inv.Link, "cannot be rebuilt under the new key")
		_, err = rotated.ByToken(context.Background(), strings.TrimPrefix(oldLink, cfg.WebBaseURL+"/t/"))
		assert.NoError(t, err, "a link already sent keeps working")

		inv, err = rotated.Resend(ctx, inv.ID)
		require.NoError(t, err)
		require.NotNil(t, inv.Link)
		assert.NotEqual(t, oldLink, *inv.Link)
		_, err = rotated.ByToken(context.Background(), strings.TrimPrefix(*inv.Link, cfg.WebBaseURL+"/t/"))
		assert.NoError(t, err)
	})

	t.Run("list pages and filters by status", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "list").Ctx
		for i := range 3 {
			_, err := svc.CreateTest(ctx, tests.CreateTest{Name: fmt.Sprintf("Draft %d", i), DeadlineAt: week})
			require.NoError(t, err)
		}
		open := openTest(t, ctx)
		page, err := svc.ListTests(ctx, tests.TestList{Limit: 2})
		require.NoError(t, err)
		require.Len(t, page.Items, 2)
		assert.Equal(t, open.ID, page.Items[0].ID, "newest first")
		assert.Equal(t, 1, page.Items[0].ModuleCount)
		require.NotNil(t, page.NextCursor)
		next, err := svc.ListTests(ctx, tests.TestList{Limit: 2, Cursor: page.NextCursor})
		require.NoError(t, err)
		assert.Len(t, next.Items, 2)
		assert.Nil(t, next.NextCursor)

		drafts, err := svc.ListTests(ctx, tests.TestList{Status: tests.StatusDraft})
		require.NoError(t, err)
		assert.Len(t, drafts.Items, 3)
		opens, err := svc.ListTests(ctx, tests.TestList{Status: tests.StatusOpen})
		require.NoError(t, err)
		assert.Len(t, opens.Items, 1)
		_, err = svc.ListTests(ctx, tests.TestList{Status: "archived"})
		assert.True(t, apperr.Is(err, apperr.CodeValidation), err)
	})

	t.Run("HTTP: create, publish, invite, resend", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, ids, "http")
		m := mcqModule(t, lib, tenant.Ctx)
		call := func(method, path, body string) *httptest.ResponseRecorder {
			req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tenant.AccessToken)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			return rec
		}
		var td struct {
			ID      string
			Status  string
			Modules []struct {
				ID       string
				ModuleID string `json:"module_id"`
			}
		}
		rec := call(http.MethodPost, "/api/v1/tests", fmt.Sprintf(
			`{"name":"Over HTTP","deadline_at":%q,"modules":[{"module_id":%q,"passing_grade":60}]}`,
			week.Format(time.RFC3339), m.ID))
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &td))
		assert.Equal(t, "draft", td.Status)
		require.Len(t, td.Modules, 1)
		assert.Contains(t, rec.Body.String(), `"invitations":{`)

		rec = call(http.MethodPut, "/api/v1/tests/"+td.ID+"/modules",
			fmt.Sprintf(`{"modules":[{"module_id":%q,"time_limit_sec":900}]}`, m.ID))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"time_limit_sec":900`)

		rec = call(http.MethodPost, "/api/v1/tests/"+td.ID+"/invitations", `{"emails":"x@example.com"}`)
		assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())

		rec = call(http.MethodPost, "/api/v1/tests/"+td.ID+"/publish", "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"status":"open"`)

		rec = call(http.MethodPost, "/api/v1/tests/"+td.ID+"/invitations", `{"emails":"x@example.com, nope"}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var res struct {
			Invited []struct{ ID, Link string }
			Skipped []struct{ Email, Reason string }
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		require.Len(t, res.Invited, 1)
		require.Len(t, res.Skipped, 1)
		assert.NotEmpty(t, res.Invited[0].Link)

		rec = call(http.MethodGet, "/api/v1/tests/"+td.ID+"/invitations?limit=10", "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), res.Invited[0].Link)
		assert.NotContains(t, rec.Body.String(), "token_hash")
		assert.NotContains(t, rec.Body.String(), "token_salt")

		rec = call(http.MethodPost, "/api/v1/invitations/"+res.Invited[0].ID+"/resend", "")
		assert.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())

		rec = call(http.MethodGet, "/api/v1/tests?status=open", "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), td.ID)

		rec = call(http.MethodDelete, "/api/v1/tests/"+td.ID, "")
		assert.Equal(t, http.StatusConflict, rec.Code)
		rec = call(http.MethodGet, "/api/v1/tests/not-a-uuid", "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		rec = call(http.MethodPost, "/api/v1/invitations/not-a-uuid/resend", "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		rec = call(http.MethodGet, "/api/v1/tests?limit=0", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})
}

// mcqModule builds a ready multiple-choice module of one question.
func mcqModule(t *testing.T, lib *library.Service, ctx context.Context) library.Module { //nolint:revive // t first
	t.Helper()
	m, err := lib.CreateModule(ctx, library.CreateModule{Type: library.ModuleMCQ, Name: "Quiz " + uuid.NewString()[:6]})
	require.NoError(t, err)
	_, err = lib.CreateQuestion(ctx, m.ID, library.QuestionInput{
		Body: ptr("2 + 2?"), Options: &[]library.OptionInput{{Body: "3"}, {Body: "4", IsCorrect: true}},
	})
	require.NoError(t, err)
	return m
}

// programmingModule builds a module of one Python question that has not
// been verified yet.
func programmingModule(t *testing.T, lib *library.Service, ctx context.Context) (library.Module, library.QuestionID) { //nolint:revive // t first
	t.Helper()
	m, err := lib.CreateModule(ctx, library.CreateModule{Type: library.ModuleProgramming, Name: "Algorithms", TotalTimeSec: 2700})
	require.NoError(t, err)
	python := library.LanguageID(1)
	q, err := lib.CreateQuestion(ctx, m.ID, library.QuestionInput{
		Body: ptr("Add two numbers"), ReferenceSource: ptr("print(sum(map(int, input().split())))"), ReferenceLanguageID: &python,
	})
	require.NoError(t, err)
	_, err = lib.ReplaceTestCases(ctx, q.ID, library.ReplaceTestCases{Cases: []library.TestCaseInput{
		{Stdin: "1 2\n", ExpectedOutput: "3\n", IsSample: true},
	}})
	require.NoError(t, err)
	return m, q.ID
}

// recordingMailer keeps every message; with fail set it refuses them all.
type recordingMailer struct {
	mu   sync.Mutex
	msgs []platform.Message
	fail error
}

func (m *recordingMailer) Send(_ context.Context, msg platform.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.msgs = append(m.msgs, msg)
	return nil
}

func (m *recordingMailer) Messages() []platform.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]platform.Message(nil), m.msgs...)
}

func ptr[T any](v T) *T { return &v }
