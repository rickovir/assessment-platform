package execution

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeJudge0 is an httptest stand-in for Judge0 CE's batch API.
type fakeJudge0 struct {
	t *testing.T

	mu      sync.Mutex
	subs    []j0Submission // decoded
	headers http.Header
	query   string

	// failPosts / failGets answer this many requests with failCode first.
	failPosts, failGets atomic.Int32
	failCode            int
	posts, gets         atomic.Int32
	// postBody, when set, replaces the token list.
	postBody string
	// result builds the GET answer for submission i.
	result func(i int, s j0Submission) j0Result
}

func newFakeJudge0(t *testing.T) (*fakeJudge0, *Judge0) {
	t.Helper()
	f := &fakeJudge0{t: t, failCode: http.StatusServiceUnavailable}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	j, err := NewJudge0(Judge0Config{BaseURL: srv.URL + "/", APIKey: "k3y", Backoff: time.Millisecond})
	require.NoError(t, err)
	return f, j
}

func unb64(t *testing.T, s string) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	require.NoError(t, err)
	return string(b)
}

func b64p(s string) *string {
	// Wrap at 60 columns like Judge0's Ruby Base64.encode64 does.
	enc := base64.StdEncoding.EncodeToString([]byte(s))
	var b strings.Builder
	for len(enc) > 60 {
		b.WriteString(enc[:60] + "\n")
		enc = enc[60:]
	}
	b.WriteString(enc + "\n")
	out := b.String()
	return &out
}

func (f *fakeJudge0) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/submissions/batch" {
		http.NotFound(w, r)
		return
	}
	f.mu.Lock()
	f.headers = r.Header.Clone()
	f.query = r.URL.RawQuery
	f.mu.Unlock()
	switch r.Method {
	case http.MethodPost:
		f.posts.Add(1)
		if f.failPosts.Add(-1) >= 0 {
			http.Error(w, "busy", f.failCode)
			return
		}
		var body struct {
			Submissions []j0Submission `json:"submissions"`
		}
		require.NoError(f.t, json.NewDecoder(r.Body).Decode(&body))
		f.mu.Lock()
		resp := make([]map[string]string, len(body.Submissions))
		for i, s := range body.Submissions {
			s.SourceCode = unb64(f.t, s.SourceCode)
			s.Stdin = unb64(f.t, s.Stdin)
			s.ExpectedOutput = unb64(f.t, s.ExpectedOutput)
			resp[i] = map[string]string{"token": "tok-" + strconv.Itoa(len(f.subs))}
			f.subs = append(f.subs, s)
		}
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		if f.postBody != "" {
			_, _ = w.Write([]byte(f.postBody))
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	case http.MethodGet:
		f.gets.Add(1)
		if f.failGets.Add(-1) >= 0 {
			http.Error(w, "busy", f.failCode)
			return
		}
		var out struct {
			Submissions []*j0Result `json:"submissions"`
		}
		f.mu.Lock()
		// Answer in reverse order to prove results are matched by token.
		toks := strings.Split(r.URL.Query().Get("tokens"), ",")
		for k := len(toks) - 1; k >= 0; k-- {
			i, err := strconv.Atoi(strings.TrimPrefix(toks[k], "tok-"))
			if err != nil || i >= len(f.subs) {
				out.Submissions = append(out.Submissions, nil)
				continue
			}
			res := f.result(i, f.subs[i])
			res.Token = toks[k]
			out.Submissions = append(out.Submissions, &res)
		}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(out)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func req(cases ...TestCase) RunRequest {
	return RunRequest{LanguageID: 71, Source: "print(input())", Cases: cases}
}

func TestJudge0SubmitSendsBase64AndLimits(t *testing.T) {
	f, j := newFakeJudge0(t)
	r := req(TestCase{Stdin: "héllo\n", ExpectedOutput: "héllo\n"}, TestCase{Stdin: "2", ExpectedOutput: "2"})
	r.Limits = Limits{CPUTime: 3 * time.Second, MemoryKB: 128 * 1024}
	id, err := j.Submit(context.Background(), r)
	require.NoError(t, err)
	assert.Equal(t, BatchID("j1:t:tok-0,tok-1"), id)

	assert.Equal(t, "base64_encoded=true", f.query)
	assert.Equal(t, "k3y", f.headers.Get("X-Auth-Token"))
	require.Len(t, f.subs, 2)
	s := f.subs[0]
	assert.Equal(t, 71, s.LanguageID)
	assert.Equal(t, "print(input())", s.SourceCode)
	assert.Equal(t, "héllo\n", s.Stdin)
	assert.Equal(t, "héllo\n", s.ExpectedOutput)
	assert.InDelta(t, 3.0, s.CPUTimeLimit, 1e-9)
	assert.InDelta(t, 6.0, s.WallTimeLimit, 1e-9) // follows a raised CPU limit
	assert.Equal(t, 128*1024, s.MemoryLimit)
	assert.Equal(t, MaxOutputKB, s.MaxFileSize)
	assert.False(t, s.EnableNetwork)
}

func TestJudge0SpecDefaultLimits(t *testing.T) {
	f, j := newFakeJudge0(t)
	_, err := j.Submit(context.Background(), req(TestCase{}))
	require.NoError(t, err)
	s := f.subs[0]
	assert.InDelta(t, 2.0, s.CPUTimeLimit, 1e-9)
	assert.InDelta(t, 5.0, s.WallTimeLimit, 1e-9)
	assert.Equal(t, 64*1024, s.MemoryLimit)
	assert.Equal(t, 1024, s.MaxFileSize)
}

func TestJudge0StatusMapping(t *testing.T) {
	cases := []struct {
		name     string
		statusID int
		stdout   string
		mode     CompareMode
		want     Status
	}{
		{"accepted", 3, "42\n", CompareTrimmed, StatusAccepted},
		{"wrong answer", 4, "41\n", CompareTrimmed, StatusWrongAnswer},
		{"trailing spaces pass when trimmed", 4, "42  \n\n", CompareTrimmed, StatusAccepted},
		{"trailing spaces fail when exact", 3, "42  \n\n", CompareExact, StatusWrongAnswer},
		{"judge0 accepted but output differs", 3, "43\n", CompareTrimmed, StatusWrongAnswer},
		{"time limit exceeded", 5, "", CompareTrimmed, StatusTimeLimitExceeded},
		{"compilation error", 6, "", CompareTrimmed, StatusCompilationError},
		{"runtime error SIGSEGV", 7, "", CompareTrimmed, StatusRuntimeError},
		{"runtime error SIGXFSZ (output over 1 MB)", 8, "", CompareTrimmed, StatusRuntimeError},
		{"runtime error NZEC", 11, "", CompareTrimmed, StatusRuntimeError},
		{"runtime error other", 12, "", CompareTrimmed, StatusRuntimeError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, j := newFakeJudge0(t)
			cpu, mem := "0.125", 2048
			f.result = func(_ int, s j0Submission) j0Result {
				return j0Result{
					StatusID: tc.statusID, Stdout: b64p(tc.stdout), ExpectedOutput: b64p(s.ExpectedOutput),
					CompileOutput: b64p("main.go:1: syntax error"), Time: &cpu, Memory: &mem,
				}
			}
			r := req(TestCase{Stdin: "6 7", ExpectedOutput: "42\n"})
			r.Compare = tc.mode
			id, err := j.Submit(context.Background(), r)
			require.NoError(t, err)
			res, err := j.Result(context.Background(), id)
			require.NoError(t, err)
			require.True(t, res.Done)
			require.Len(t, res.Cases, 1)
			c := res.Cases[0]
			assert.Equal(t, tc.want, c.Status)
			assert.Equal(t, "tok-0", c.Token)
			assert.Equal(t, 125*time.Millisecond, c.Time)
			assert.Equal(t, 2048, c.MemoryKB)
			assert.Equal(t, tc.stdout, c.Stdout)
			assert.Equal(t, "main.go:1: syntax error", c.CompileOutput)
		})
	}
}

func TestJudge0ResultNotDoneWhileRunning(t *testing.T) {
	f, j := newFakeJudge0(t)
	f.result = func(i int, s j0Submission) j0Result {
		if i == 1 {
			return j0Result{StatusID: 2}
		}
		return j0Result{StatusID: 3, Stdout: b64p(s.ExpectedOutput), ExpectedOutput: b64p(s.ExpectedOutput)}
	}
	id, err := j.Submit(context.Background(), req(TestCase{ExpectedOutput: "a"}, TestCase{ExpectedOutput: "b"}, TestCase{ExpectedOutput: "c"}))
	require.NoError(t, err)
	res, err := j.Result(context.Background(), id)
	require.NoError(t, err)
	assert.False(t, res.Done)
	assert.Equal(t, []Status{StatusAccepted, StatusQueued, StatusAccepted},
		[]Status{res.Cases[0].Status, res.Cases[1].Status, res.Cases[2].Status})
	assert.Equal(t, "c", res.Cases[2].Stdout, "results keep request order")
}

func TestJudge0TrimsOutputTo4KB(t *testing.T) {
	f, j := newFakeJudge0(t)
	long := strings.Repeat("x", MaxStoredOutput-1) + "é" + "tail" // é straddles the cut
	f.result = func(int, j0Submission) j0Result {
		return j0Result{StatusID: 4, Stdout: b64p(long), Stderr: b64p("short"), ExpectedOutput: b64p("x")}
	}
	id, err := j.Submit(context.Background(), req(TestCase{ExpectedOutput: "x"}))
	require.NoError(t, err)
	res, err := j.Result(context.Background(), id)
	require.NoError(t, err)
	c := res.Cases[0]
	assert.Equal(t, StatusWrongAnswer, c.Status)
	assert.True(t, c.Truncated)
	assert.Equal(t, strings.Repeat("x", MaxStoredOutput-1), c.Stdout, "a split rune is dropped")
	assert.Equal(t, "short", c.Stderr)
}

func TestJudge0ComparesFullOutputBeforeCutting(t *testing.T) {
	f, j := newFakeJudge0(t)
	want := strings.Repeat("y", 10_000)
	f.result = func(_ int, s j0Submission) j0Result {
		return j0Result{StatusID: 3, Stdout: b64p(want + "\n"), ExpectedOutput: b64p(s.ExpectedOutput)}
	}
	id, err := j.Submit(context.Background(), req(TestCase{ExpectedOutput: want}))
	require.NoError(t, err)
	res, err := j.Result(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, StatusAccepted, res.Cases[0].Status)
	assert.Len(t, res.Cases[0].Stdout, MaxStoredOutput)
}

func TestJudge0RetriesJudge0Errors(t *testing.T) {
	for _, code := range []int{http.StatusInternalServerError, http.StatusBadGateway, http.StatusTooManyRequests} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			f, j := newFakeJudge0(t)
			f.failCode = code
			f.failPosts.Store(2)
			f.failGets.Store(2)
			f.result = func(_ int, s j0Submission) j0Result {
				return j0Result{StatusID: 3, Stdout: b64p(s.ExpectedOutput), ExpectedOutput: b64p(s.ExpectedOutput)}
			}
			id, err := j.Submit(context.Background(), req(TestCase{ExpectedOutput: "1"}))
			require.NoError(t, err)
			assert.Equal(t, int32(3), f.posts.Load(), "two failures, then success on the third attempt")
			res, err := j.Result(context.Background(), id)
			require.NoError(t, err)
			assert.Equal(t, int32(3), f.gets.Load())
			assert.Equal(t, StatusAccepted, res.Cases[0].Status)
		})
	}
}

func TestJudge0GivesUpAfterThreeAttempts(t *testing.T) {
	f, j := newFakeJudge0(t)
	f.failPosts.Store(100)
	m := &recordingMetrics{}
	j.cfg.Metrics = m
	_, err := j.Submit(context.Background(), req(TestCase{}))
	require.ErrorIs(t, err, ErrUnavailable)
	assert.NotErrorIs(t, err, ErrInvalidRequest)
	assert.Equal(t, int32(3), f.posts.Load())
	assert.Equal(t, 3, m.errors)
}

func TestJudge0InternalErrorIsRetryableFailure(t *testing.T) {
	f, j := newFakeJudge0(t)
	f.result = func(int, j0Submission) j0Result { return j0Result{StatusID: 13, Message: b64p("box died")} }
	id, err := j.Submit(context.Background(), req(TestCase{}))
	require.NoError(t, err)
	_, err = j.Result(context.Background(), id)
	require.ErrorIs(t, err, ErrUnavailable)
	assert.Contains(t, err.Error(), "box died")
}

func TestJudge0DoesNotRetryWrongAnswer(t *testing.T) {
	f, j := newFakeJudge0(t)
	f.result = func(int, j0Submission) j0Result {
		return j0Result{StatusID: 4, Stdout: b64p("nope"), ExpectedOutput: b64p("yes")}
	}
	id, err := j.Submit(context.Background(), req(TestCase{ExpectedOutput: "yes"}))
	require.NoError(t, err)
	res, err := j.Result(context.Background(), id)
	require.NoError(t, err, "a wrong answer is a result, not an error")
	assert.Equal(t, StatusWrongAnswer, res.Cases[0].Status)
	assert.Equal(t, int32(1), f.posts.Load())
	assert.Equal(t, int32(1), f.gets.Load())
}

func TestJudge0DoesNotRetryClientErrors(t *testing.T) {
	f, j := newFakeJudge0(t)
	f.failCode = http.StatusUnprocessableEntity
	f.failPosts.Store(1)
	_, err := j.Submit(context.Background(), req(TestCase{}))
	require.ErrorIs(t, err, ErrInvalidRequest)
	assert.Equal(t, int32(1), f.posts.Load())
}

func TestJudge0BadKeyIsUnavailableNotRetried(t *testing.T) {
	f, j := newFakeJudge0(t)
	f.failCode = http.StatusUnauthorized
	f.failPosts.Store(1)
	_, err := j.Submit(context.Background(), req(TestCase{}))
	require.ErrorIs(t, err, ErrUnavailable)
	assert.Contains(t, err.Error(), "JUDGE0_API_KEY")
	assert.Equal(t, int32(1), f.posts.Load())
}

func TestJudge0PerCaseValidationError(t *testing.T) {
	f, j := newFakeJudge0(t)
	f.postBody = `[{"token":"tok-0"},{"language_id":["language with id 999 doesn't exist"]}]`
	_, err := j.Submit(context.Background(), req(TestCase{}, TestCase{}))
	require.ErrorIs(t, err, ErrInvalidRequest)
	assert.Contains(t, err.Error(), "case 2")
	assert.Contains(t, err.Error(), "doesn't exist")
}

func TestJudge0RejectsBadRequestsWithoutCalling(t *testing.T) {
	f, j := newFakeJudge0(t)
	many := make([]TestCase, MaxCases+1)
	bad := []RunRequest{
		{Source: "x", Cases: []TestCase{{}}},
		{LanguageID: 71, Source: "  ", Cases: []TestCase{{}}},
		{LanguageID: 71, Source: strings.Repeat("a", MaxSourceBytes+1), Cases: []TestCase{{}}},
		{LanguageID: 71, Source: "x"},
		{LanguageID: 71, Source: "x", Cases: many},
		{LanguageID: 71, Source: "x", Cases: []TestCase{{}}, Limits: Limits{CPUTime: 16 * time.Second}},
		{LanguageID: 71, Source: "x", Cases: []TestCase{{}}, Limits: Limits{MemoryKB: MaxMemoryKB + 1}},
		{LanguageID: 71, Source: "x", Cases: []TestCase{{}}, Limits: Limits{CPUTime: 3 * time.Second, WallTime: 2 * time.Second}},
		{LanguageID: 71, Source: "x", Cases: []TestCase{{}}, Compare: CompareMode(9)},
	}
	for i, r := range bad {
		_, err := j.Submit(context.Background(), r)
		assert.ErrorIs(t, err, ErrInvalidRequest, "request %d", i)
	}
	assert.Equal(t, int32(0), f.posts.Load())
}

func TestJudge0ResultRejectsUnknownBatch(t *testing.T) {
	f, j := newFakeJudge0(t)
	for _, id := range []BatchID{"", "fake:1", "j1:t:", "j1:q:abc", "j1:t:a&b=c"} {
		_, err := j.Result(context.Background(), id)
		assert.ErrorIs(t, err, ErrNotFound, "id %q", id)
	}
	assert.Equal(t, int32(0), f.gets.Load())

	f.result = func(int, j0Submission) j0Result { return j0Result{StatusID: 3} }
	_, err := j.Result(context.Background(), "j1:t:tok-99")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestJudge0RapidAPIHeaders(t *testing.T) {
	var got http.Header
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		got = r.Header.Clone()
		return &http.Response{StatusCode: 201, Body: http.NoBody, Header: http.Header{}}, nil
	})
	j, err := NewJudge0(Judge0Config{
		BaseURL: "https://judge0-ce.p.rapidapi.com", APIKey: "rk", MaxAttempts: 1,
		HTTPClient: &http.Client{Transport: rt},
	})
	require.NoError(t, err)
	_, _ = j.Submit(context.Background(), req(TestCase{}))
	assert.Equal(t, "rk", got.Get("X-RapidAPI-Key"))
	assert.Equal(t, "judge0-ce.p.rapidapi.com", got.Get("X-RapidAPI-Host"))
	assert.Empty(t, got.Get("X-Auth-Token"))
}

func TestNewJudge0RequiresURL(t *testing.T) {
	for _, u := range []string{"", "judge0:2358", "ftp://x"} {
		_, err := NewJudge0(Judge0Config{BaseURL: u})
		assert.Error(t, err, u)
	}
}

func TestJudge0StopsRetryingWhenContextEnds(t *testing.T) {
	f, j := newFakeJudge0(t)
	j.cfg.Backoff = time.Hour
	f.failPosts.Store(100)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := j.Submit(ctx, req(TestCase{}))
	require.ErrorIs(t, err, ErrUnavailable)
	assert.True(t, errors.Is(err, context.DeadlineExceeded))
	assert.Equal(t, int32(1), f.posts.Load())
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type recordingMetrics struct {
	mu     sync.Mutex
	calls  int
	errors int
}

func (m *recordingMetrics) ObserveJudge0(_ string, _ time.Duration, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if err != nil {
		m.errors++
	}
}
