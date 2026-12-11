package grading_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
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
	"github.com/assessment-platform/api/internal/server"
)

const python = library.LanguageID(1)

// One Postgres for every M6 integration check; each subtest seeds its own
// companies. Jobs are inserted for real but worked by calling
// GradeSubmission directly with an execution.FakeRunner.
func TestGradingIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db := pgtest.Start(t)
	logger := platform.NewLogger(io.Discard, "error", false)
	jobs, err := platform.NewJobs(db, cfg, nil, logger)
	require.NoError(t, err)
	lib := library.NewService(library.NewRepository(db), jobs)
	svc := grading.NewService(grading.NewRepository(db), lib, jobs)
	rec := &recorder{}
	svc.SetScoreRecorder(rec)
	ids := identitytest.Service(t, cfg, db)
	router, err := server.New(server.Deps{Config: cfg, DB: db, Jobs: jobs})
	require.NoError(t, err)

	// adder plays a correct "add two numbers" program: a case passes when
	// its expected output is the sum of its stdin.
	adder := &execution.FakeRunner{Script: func(req execution.RunRequest) execution.RunResult {
		res := execution.RunResult{Done: true}
		for i, c := range req.Cases {
			sum := 0
			for _, f := range strings.Fields(c.Stdin) {
				n, _ := strconv.Atoi(f)
				sum += n
			}
			out := strconv.Itoa(sum) + "\n"
			st := execution.StatusWrongAnswer
			if strings.TrimSpace(c.ExpectedOutput) == strings.TrimSpace(out) {
				st = execution.StatusAccepted
			}
			res.Cases = append(res.Cases, execution.CaseResult{
				Token: fmt.Sprintf("tok-%d", i), Status: st, Time: 12 * time.Millisecond, MemoryKB: 2048, Stdout: out,
			})
		}
		return res
	}}
	grade := func(t *testing.T, ctx context.Context, r execution.CodeRunner, s grading.Submission) grading.Submission { //nolint:revive // t first
		t.Helper()
		require.NoError(t, svc.GradeSubmission(ctx, r, s.ID, s.Revision, time.Millisecond, false))
		got, err := svc.Get(ctx, s.ID)
		require.NoError(t, err)
		return got
	}
	submit := func(t *testing.T, ctx context.Context, qid library.QuestionID, answer uuid.UUID) grading.Submission { //nolint:revive // t first
		t.Helper()
		s, err := svc.Create(ctx, grading.NewSubmission{
			AnswerID: answer, QuestionID: qid, LanguageID: python, Source: "print(sum(map(int, input().split())))", Kind: grading.KindSubmit,
		})
		require.NoError(t, err)
		return s
	}

	t.Run("company isolation: submissions", func(t *testing.T) {
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "code submission",
			Create: func(ctx context.Context) (string, error) {
				qid := programmingQuestion(t, lib, ctx, cases("1 2", "3", true))
				s, err := svc.Create(ctx, grading.NewSubmission{
					AnswerID: answerFor(t, db, ctx, qid), QuestionID: qid, LanguageID: python, Source: "x", Kind: grading.KindSubmit,
				})
				if err != nil {
					return "", err
				}
				if err := svc.GradeSubmission(ctx, adder, s.ID, s.Revision, time.Millisecond, false); err != nil {
					return "", err
				}
				return s.ID.String(), nil
			},
			Read: func(ctx context.Context, id string) error {
				sid := grading.SubmissionID(uuid.MustParse(id))
				s, err := svc.Get(ctx, sid)
				if err != nil {
					return err
				}
				if _, err := svc.Latest(ctx, s.AnswerID, grading.KindSubmit); err != nil {
					return err
				}
				_, err = svc.Regrade(ctx, sid)
				return err
			},
		})
	})

	t.Run("company isolation: another company's question", func(t *testing.T) {
		a := identitytest.NewTenant(t, ids, "q-a").Ctx
		b := identitytest.NewTenant(t, ids, "q-b").Ctx
		theirs := programmingQuestion(t, lib, b, cases("1 2", "3", true))
		_, err := svc.Create(a, grading.NewSubmission{
			AnswerID: uuid.New(), QuestionID: theirs, LanguageID: python, Source: "x", Kind: grading.KindSubmit,
		})
		assert.True(t, apperr.Is(err, apperr.CodeNotFound), "got %v", err)
	})

	t.Run("re-grade over HTTP is company-scoped", func(t *testing.T) {
		a := identitytest.NewTenant(t, ids, "http-a")
		b := identitytest.NewTenant(t, ids, "http-b")
		qid := programmingQuestion(t, lib, a.Ctx, cases("1 2", "3", true))
		s := grade(t, a.Ctx, adder, submit(t, a.Ctx, qid, answerFor(t, db, a.Ctx, qid)))

		status, body := post(t, router, b.AccessToken, "/api/v1/code-submissions/"+s.ID.String()+"/regrade")
		assert.Equal(t, http.StatusNotFound, status, body)
		status, body = post(t, router, "", "/api/v1/code-submissions/"+s.ID.String()+"/regrade")
		assert.Equal(t, http.StatusUnauthorized, status, body)
		status, body = post(t, router, a.AccessToken, "/api/v1/code-submissions/not-a-uuid/regrade")
		assert.Equal(t, http.StatusNotFound, status, body)

		status, body = post(t, router, a.AccessToken, "/api/v1/code-submissions/"+s.ID.String()+"/regrade")
		require.Equal(t, http.StatusAccepted, status, body)
		var got struct {
			ID       string   `json:"id"`
			Status   string   `json:"status"`
			Revision int      `json:"revision"`
			Score    *float64 `json:"score"`
			Cases    []any    `json:"cases"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &got))
		assert.Equal(t, s.ID.String(), got.ID)
		assert.Equal(t, "queued", got.Status)
		assert.Equal(t, 2, got.Revision)
		assert.Nil(t, got.Score)
		assert.NotNil(t, got.Cases, "cases is [] not null")

		status, body = post(t, router, a.AccessToken, "/api/v1/code-submissions/"+s.ID.String()+"/regrade")
		assert.Equal(t, http.StatusConflict, status, "already being graded: %s", body)
	})

	t.Run("done when 2: re-grading after a fixed test case changes the total", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "regrade").Ctx
		// The second case's expected output is wrong (2 + 2 is not 5), so a
		// correct program loses its 3 points.
		qid := programmingQuestion(t, lib, ctx, cases("1 2", "3", true), weighted(cases("2 2", "5", false), 3))
		answer := answerFor(t, db, ctx, qid)
		s := grade(t, ctx, adder, submit(t, ctx, qid, answer))
		require.Equal(t, grading.StatusGraded, s.Status)
		assert.Equal(t, 1.0, *s.Score)
		assert.Equal(t, 4.0, *s.MaxScore)
		require.Len(t, s.Cases, 2)
		assert.Equal(t, grading.CaseAccepted, s.Cases[0].Status)
		assert.Equal(t, grading.CaseWrongAnswer, s.Cases[1].Status)

		// What M5 would hold: one programming module passing at 50 %, and
		// an MCQ module of 2 / 2.
		g := rec.last(t, s.ID)
		assert.Equal(t, grading.GradedSubmission{
			SubmissionID: s.ID, AnswerID: answer, QuestionID: qid, Status: grading.StatusGraded, Score: 1, MaxScore: 4, Revision: 1,
		}, g)
		mcq := grading.ScoreModule(2, 2, 50)
		before := grading.ScoreTest([]grading.ModuleScore{grading.ScoreModule(g.Score, g.MaxScore, 50), mcq})
		assert.Equal(t, grading.TestScore{Earned: 3, Possible: 6, Percent: 50, Passed: false}, before)

		// The recruiter fixes the case and re-grades.
		_, err := lib.ReplaceTestCases(ctx, qid, library.ReplaceTestCases{Cases: []library.TestCaseInput{
			cases("1 2", "3", true), weighted(cases("2 2", "4", false), 3),
		}})
		require.NoError(t, err)
		again, err := svc.Regrade(ctx, s.ID)
		require.NoError(t, err)
		assert.Equal(t, grading.StatusQueued, again.Status)
		assert.Empty(t, again.Cases)
		again = grade(t, ctx, adder, again)
		require.Equal(t, grading.StatusGraded, again.Status)
		assert.Equal(t, 4.0, *again.Score)
		assert.Equal(t, 2, again.Revision)

		g = rec.last(t, s.ID)
		assert.Equal(t, 2, g.Revision)
		assert.Equal(t, 4.0, g.Score)
		after := grading.ScoreTest([]grading.ModuleScore{grading.ScoreModule(g.Score, g.MaxScore, 50), mcq})
		assert.Equal(t, grading.TestScore{Earned: 6, Possible: 6, Percent: 100, Passed: true}, after)
		assert.NotEqual(t, before, after)

		// The grader reads the new score too.
		pts, pending, err := grading.DefaultRegistry(svc).Grade(ctx, mustGradingView(t, lib, ctx, qid), grading.Answer{ID: answer, SubmissionID: &s.ID})
		require.NoError(t, err)
		assert.False(t, pending)
		assert.Equal(t, 4.0, pts)
	})

	t.Run("a stale job does nothing after a re-grade", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "stale").Ctx
		qid := programmingQuestion(t, lib, ctx, cases("1 2", "3", true))
		s := grade(t, ctx, adder, submit(t, ctx, qid, answerFor(t, db, ctx, qid)))
		again, err := svc.Regrade(ctx, s.ID)
		require.NoError(t, err)
		require.NoError(t, svc.GradeSubmission(ctx, adder, s.ID, 1, time.Millisecond, false))
		got, err := svc.Get(ctx, s.ID)
		require.NoError(t, err)
		assert.Equal(t, grading.StatusQueued, got.Status, "revision 1's job must not grade revision 2")
		got = grade(t, ctx, adder, again)
		assert.Equal(t, grading.StatusGraded, got.Status)

		// A repeated job for a finished revision only tells M5 again.
		n := rec.count()
		require.NoError(t, svc.GradeSubmission(ctx, adder, s.ID, 2, time.Millisecond, false))
		assert.Equal(t, n+1, rec.count())
	})

	t.Run("sandbox failures retry, then mark error for re-grade", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "sandbox").Ctx
		qid := programmingQuestion(t, lib, ctx, cases("1 2", "3", true))
		s := submit(t, ctx, qid, answerFor(t, db, ctx, qid))
		down := &execution.FakeRunner{SubmitErr: execution.ErrUnavailable}

		err := svc.GradeSubmission(ctx, down, s.ID, 1, time.Millisecond, false)
		assert.ErrorIs(t, err, execution.ErrUnavailable, "returned so River retries")
		got, err := svc.Get(ctx, s.ID)
		require.NoError(t, err)
		assert.Equal(t, grading.StatusRunning, got.Status)

		err = svc.GradeSubmission(ctx, down, s.ID, 1, time.Millisecond, true)
		assert.ErrorIs(t, err, execution.ErrUnavailable)
		got, err = svc.Get(ctx, s.ID)
		require.NoError(t, err)
		assert.Equal(t, grading.StatusError, got.Status)
		require.NotNil(t, got.Error)
		assert.Contains(t, *got.Error, "re-grade")
		assert.Equal(t, grading.StatusError, rec.last(t, s.ID).Status)

		again, err := svc.Regrade(ctx, s.ID)
		require.NoError(t, err)
		got = grade(t, ctx, adder, again)
		assert.Equal(t, grading.StatusGraded, got.Status)
		assert.Nil(t, got.Error)
		assert.Equal(t, 1.0, *got.Score)
	})

	t.Run("an invalid run is an error at once", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "invalid").Ctx
		qid := programmingQuestion(t, lib, ctx, cases("1 2", "3", true))
		s := submit(t, ctx, qid, answerFor(t, db, ctx, qid))
		bad := &execution.FakeRunner{SubmitErr: fmt.Errorf("%w: JUDGE0_URL is not set", execution.ErrInvalidRequest)}
		require.NoError(t, svc.GradeSubmission(ctx, bad, s.ID, 1, time.Millisecond, false), "no retry")
		got, err := svc.Get(ctx, s.ID)
		require.NoError(t, err)
		assert.Equal(t, grading.StatusError, got.Status)
		assert.Contains(t, *got.Error, "JUDGE0_URL")
	})

	t.Run("a retried job polls its batch instead of running again", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "resume").Ctx
		qid := programmingQuestion(t, lib, ctx, cases("1 2", "3", true))
		s := submit(t, ctx, qid, answerFor(t, db, ctx, qid))
		slow := &execution.FakeRunner{PendingPolls: 1000}
		short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		err := svc.GradeSubmission(short, slow, s.ID, 1, time.Millisecond, false)
		cancel()
		require.ErrorIs(t, err, context.DeadlineExceeded)
		slow.PendingPolls = 0
		got := grade(t, ctx, slow, s)
		assert.Equal(t, grading.StatusGraded, got.Status)
		assert.Len(t, slow.Submitted(), 1, "the code ran once")
	})

	t.Run("run: sample cases, custom input and limits", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "run").Ctx
		qid := programmingQuestion(t, lib, ctx, cases("1 2", "3", true), cases("5 5", "10", false))
		answer := answerFor(t, db, ctx, qid)
		run := func(custom *string) (grading.Submission, error) {
			return svc.Create(ctx, grading.NewSubmission{
				AnswerID: answer, QuestionID: qid, LanguageID: python, Source: "x", Kind: grading.KindRun, CustomStdin: custom,
			})
		}
		s, err := run(nil)
		require.NoError(t, err)
		s = grade(t, ctx, adder, s)
		require.Len(t, s.Cases, 1, "a run runs the samples only")
		assert.True(t, s.Cases[0].IsSample)
		assert.Equal(t, 1.0, *s.MaxScore)

		_, err = run(nil)
		assert.True(t, apperr.Is(err, apperr.CodeRateLimited), "5 s between runs: %v", err)

		age(t, db, answer)
		in := "40 2\n"
		s, err = run(&in)
		require.NoError(t, err)
		s = grade(t, ctx, adder, s)
		require.Len(t, s.Cases, 1)
		assert.Equal(t, grading.CaseRan, s.Cases[0].Status)
		assert.Equal(t, "42\n", s.Cases[0].Stdout)
		assert.Nil(t, s.Cases[0].TestCaseID)

		latest, err := svc.Latest(ctx, answer, grading.KindRun)
		require.NoError(t, err)
		assert.Equal(t, s.ID, latest.ID)
		_, err = svc.Latest(ctx, answer, grading.KindSubmit)
		assert.True(t, apperr.Is(err, apperr.CodeNotFound))

		for range grading.MaxRunsPerAnswer - 2 {
			age(t, db, answer)
			_, err = run(nil)
			require.NoError(t, err)
		}
		age(t, db, answer)
		_, err = run(nil)
		assert.True(t, apperr.Is(err, apperr.CodeRateLimited), "10 runs per answer: %v", err)

		_, err = svc.Regrade(ctx, s.ID)
		assert.True(t, apperr.Is(err, apperr.CodeConflict), "runs are not re-graded")
	})

	t.Run("hidden cases are hidden from the candidate", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "hidden").Ctx
		qid := programmingQuestion(t, lib, ctx, cases("1 2", "3", true), cases("5 5", "11", false))
		s := grade(t, ctx, adder, submit(t, ctx, qid, answerFor(t, db, ctx, qid)))
		v := s.CandidateView()
		assert.Equal(t, "3\n", v.Cases[0].Stdout)
		assert.Empty(t, v.Cases[1].Stdout)
		assert.Equal(t, grading.CaseWrongAnswer, v.Cases[1].Status)
	})

	t.Run("create checks its input", func(t *testing.T) {
		ctx := identitytest.NewTenant(t, ids, "checks").Ctx
		qid := programmingQuestion(t, lib, ctx, cases("1 2", "3", true))
		in := "1"
		bad := []grading.NewSubmission{
			{QuestionID: qid, LanguageID: python, Source: " ", Kind: grading.KindSubmit},
			{QuestionID: qid, LanguageID: python, Source: strings.Repeat("x", grading.MaxSourceBytes+1), Kind: grading.KindSubmit},
			{QuestionID: qid, LanguageID: python, Source: "x", Kind: "compile"},
			{QuestionID: qid, LanguageID: python, Source: "x", Kind: grading.KindSubmit, CustomStdin: &in},
			{QuestionID: qid, LanguageID: 999, Source: "x", Kind: grading.KindSubmit},
		}
		for i, b := range bad {
			b.AnswerID = uuid.New()
			_, err := svc.Create(ctx, b)
			assert.Truef(t, apperr.Is(err, apperr.CodeValidation), "case %d: %v", i, err)
		}
		mcqModule, err := lib.CreateModule(ctx, library.CreateModule{Type: library.ModuleMCQ, Name: "Quiz"})
		require.NoError(t, err)
		mq, err := lib.CreateQuestion(ctx, mcqModule.ID, library.QuestionInput{
			Body: ptr("2 + 2?"), Options: &[]library.OptionInput{{Body: "3"}, {Body: "4", IsCorrect: true}},
		})
		require.NoError(t, err)
		_, err = svc.Create(ctx, grading.NewSubmission{
			AnswerID: uuid.New(), QuestionID: mq.ID, LanguageID: python, Source: "x", Kind: grading.KindSubmit,
		})
		assert.True(t, apperr.Is(err, apperr.CodeValidation), "an MCQ question takes no code: %v", err)
	})
}

// recorder is a ScoreRecorder that keeps every call, as M5 will receive them.
type recorder struct {
	mu    sync.Mutex
	calls []grading.GradedSubmission
}

func (r *recorder) SubmissionGraded(_ context.Context, g grading.GradedSubmission) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, g)
	return nil
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

func (r *recorder) last(t *testing.T, id grading.SubmissionID) grading.GradedSubmission {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.calls) - 1; i >= 0; i-- {
		if r.calls[i].SubmissionID == id {
			return r.calls[i]
		}
	}
	t.Fatalf("no score recorded for %s", id)
	return grading.GradedSubmission{}
}

func cases(stdin, out string, sample bool) library.TestCaseInput {
	return library.TestCaseInput{Stdin: stdin + "\n", ExpectedOutput: out + "\n", IsSample: sample}
}

func weighted(c library.TestCaseInput, w float64) library.TestCaseInput {
	c.Weight = w
	return c
}

// programmingQuestion builds a Python question with the given test cases.
func programmingQuestion(t *testing.T, lib *library.Service, ctx context.Context, tcs ...library.TestCaseInput) library.QuestionID { //nolint:revive // t first
	t.Helper()
	m, err := lib.CreateModule(ctx, library.CreateModule{Type: library.ModuleProgramming, Name: "Algorithms " + uuid.NewString()[:6]})
	require.NoError(t, err)
	lang := python
	q, err := lib.CreateQuestion(ctx, m.ID, library.QuestionInput{
		Body: ptr("Add two numbers"), ReferenceSource: ptr("print(sum(map(int, input().split())))"), ReferenceLanguageID: &lang,
	})
	require.NoError(t, err)
	_, err = lib.ReplaceTestCases(ctx, q.ID, library.ReplaceTestCases{Cases: tcs})
	require.NoError(t, err)
	return q.ID
}

func mustGradingView(t *testing.T, lib *library.Service, ctx context.Context, id library.QuestionID) library.GradingQuestion { //nolint:revive // t first
	t.Helper()
	q, err := lib.GradingView(ctx, id)
	require.NoError(t, err)
	return q
}

// age moves an answer's runs a minute into the past, past the 5 s spacing.
func age(t *testing.T, db *platform.DB, answer uuid.UUID) {
	t.Helper()
	_, err := db.Exec(context.Background(),
		"UPDATE code_submissions SET created_at = created_at - interval '1 minute' WHERE answer_id = $1", answer)
	require.NoError(t, err)
}

// answerFor makes an answer of M5's to qid: answers.id is the foreign key
// of code_submissions.answer_id. It writes the rows an invitation and an
// attempt would leave, as directly as the schema allows.
func answerFor(t *testing.T, db *platform.DB, ctx context.Context, qid library.QuestionID) uuid.UUID { //nolint:revive // t first
	t.Helper()
	cid, err := identity.CompanyFromContext(ctx)
	require.NoError(t, err)
	var id uuid.UUID
	err = db.QueryRow(context.Background(), `
WITH q AS (SELECT module_id FROM questions WHERE company_id = $1 AND id = $2),
t AS (INSERT INTO tests (company_id, name, deadline_at) VALUES ($1, 'Grading', now() + interval '1 day') RETURNING id),
tm AS (INSERT INTO test_modules (company_id, test_id, module_id, position, time_limit_sec)
       SELECT $1, t.id, q.module_id, 0, 600 FROM t, q RETURNING id, test_id),
c AS (INSERT INTO candidates (company_id, email) VALUES ($1, gen_random_uuid() || '@example.com') RETURNING id),
i AS (INSERT INTO invitations (company_id, test_id, candidate_id, token_hash, token_salt)
      SELECT $1, t.id, c.id, sha256(gen_random_uuid()::text::bytea), substring(sha256(gen_random_uuid()::text::bytea) FROM 1 FOR 16)
      FROM t, c RETURNING id, test_id),
a AS (INSERT INTO attempts (company_id, invitation_id, test_id) SELECT $1, i.id, i.test_id FROM i RETURNING id),
m AS (INSERT INTO module_attempts (company_id, attempt_id, test_module_id, started_at, deadline_at, question_order)
      SELECT $1, a.id, tm.id, now(), now() + interval '10 minutes', ARRAY[$2::uuid] FROM a, tm RETURNING id)
INSERT INTO answers (company_id, module_attempt_id, question_id) SELECT $1, m.id, $2 FROM m RETURNING id`,
		cid.UUID(), qid.UUID()).Scan(&id)
	require.NoError(t, err)
	return id
}

func post(t *testing.T, h http.Handler, token, path string) (int, string) {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func ptr[T any](v T) *T { return &v }
