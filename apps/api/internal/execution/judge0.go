package execution

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Judge0Config configures the Judge0 CE client. Only the worker builds one.
type Judge0Config struct {
	// BaseURL is JUDGE0_URL, e.g. https://judge0.internal:2358.
	BaseURL string
	// APIKey is JUDGE0_API_KEY. It is sent in AuthHeader, or as
	// X-RapidAPI-Key when BaseURL is a RapidAPI host.
	APIKey string
	// AuthHeader defaults to X-Auth-Token, Judge0's AUTHN_HEADER default.
	AuthHeader string
	// HTTPClient defaults to a client with a 30 s timeout.
	HTTPClient *http.Client
	// MaxAttempts per HTTP call on Judge0 errors (network, 5xx, 408, 429).
	// Default 3. A wrong answer is a result and is never retried.
	MaxAttempts int
	// Backoff before the second attempt; it doubles each time. Default 500 ms.
	Backoff time.Duration
	// MaxConcurrent caps in-flight requests to Judge0 from this process.
	// Default 8. The grading queue's own cap (M6) sits in front of it.
	MaxConcurrent int
	// Metrics receives one observation per HTTP attempt. Optional.
	Metrics Metrics
}

// Metrics records Judge0 call time and errors (Prometheus in production).
type Metrics interface {
	// ObserveJudge0 is called once per HTTP attempt. op is "submit" or
	// "result"; err is nil on success.
	ObserveJudge0(op string, d time.Duration, err error)
}

// Judge0 is a CodeRunner backed by Judge0 CE's batch API.
type Judge0 struct {
	base     *url.URL
	cfg      Judge0Config
	rapidAPI bool
	sem      chan struct{}
}

var _ CodeRunner = (*Judge0)(nil)

// maxResponseBytes bounds a batch response: 20 cases of 1 MB output each,
// base64 encoded, plus stderr.
const maxResponseBytes = 64 << 20

// NewJudge0 checks cfg and returns a client.
func NewJudge0(cfg Judge0Config) (*Judge0, error) {
	u, err := url.Parse(strings.TrimRight(cfg.BaseURL, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("JUDGE0_URL must be an http(s) URL, got %q", cfg.BaseURL)
	}
	if cfg.AuthHeader == "" {
		cfg.AuthHeader = "X-Auth-Token"
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = 3
	}
	if cfg.Backoff <= 0 {
		cfg.Backoff = 500 * time.Millisecond
	}
	if cfg.MaxConcurrent < 1 {
		cfg.MaxConcurrent = 8
	}
	return &Judge0{
		base:     u,
		cfg:      cfg,
		rapidAPI: strings.HasSuffix(u.Hostname(), ".rapidapi.com"),
		sem:      make(chan struct{}, cfg.MaxConcurrent),
	}, nil
}

type j0Submission struct {
	LanguageID     int     `json:"language_id"`
	SourceCode     string  `json:"source_code"`
	Stdin          string  `json:"stdin"`
	ExpectedOutput string  `json:"expected_output"`
	CPUTimeLimit   float64 `json:"cpu_time_limit"`
	WallTimeLimit  float64 `json:"wall_time_limit"`
	MemoryLimit    int     `json:"memory_limit"`
	MaxFileSize    int     `json:"max_file_size"`
	EnableNetwork  bool    `json:"enable_network"`
}

// Submit sends every case as one POST /submissions/batch with base64 data.
func (j *Judge0) Submit(ctx context.Context, req RunRequest) (BatchID, error) {
	req, err := req.normalize()
	if err != nil {
		return "", err
	}
	b64 := base64.StdEncoding.EncodeToString
	subs := make([]j0Submission, len(req.Cases))
	for i, c := range req.Cases {
		subs[i] = j0Submission{
			LanguageID:     req.LanguageID,
			SourceCode:     b64([]byte(req.Source)),
			Stdin:          b64([]byte(c.Stdin)),
			ExpectedOutput: b64([]byte(c.ExpectedOutput)),
			CPUTimeLimit:   req.Limits.CPUTime.Seconds(),
			WallTimeLimit:  req.Limits.WallTime.Seconds(),
			MemoryLimit:    req.Limits.MemoryKB,
			MaxFileSize:    MaxOutputKB,
			EnableNetwork:  false,
		}
	}
	var raw []json.RawMessage
	q := url.Values{"base64_encoded": {"true"}}
	body := map[string]any{"submissions": subs}
	if err := j.do(ctx, "submit", http.MethodPost, "/submissions/batch", q, body, &raw); err != nil {
		return "", err
	}
	if len(raw) != len(subs) {
		return "", fmt.Errorf("%w: judge0 returned %d tokens for %d cases", ErrUnavailable, len(raw), len(subs))
	}
	var problems []string
	tokens := make([]string, len(raw))
	for i, r := range raw {
		var created struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(r, &created); err != nil || created.Token == "" {
			// Judge0 reports a per-case validation error in place of a token.
			problems = append(problems, fmt.Sprintf("case %d: %s", i+1, string(r)))
			continue
		}
		tokens[i] = created.Token
	}
	if len(problems) > 0 {
		return "", invalid("judge0 rejected the batch: " + strings.Join(problems, "; "))
	}
	return encodeBatchID(req.Compare, tokens), nil
}

type j0Result struct {
	Token          string  `json:"token"`
	StatusID       int     `json:"status_id"`
	Stdout         *string `json:"stdout"`
	Stderr         *string `json:"stderr"`
	CompileOutput  *string `json:"compile_output"`
	Message        *string `json:"message"`
	ExpectedOutput *string `json:"expected_output"`
	Time           *string `json:"time"`
	Memory         *int    `json:"memory"`
}

const resultFields = "token,status_id,stdout,stderr,compile_output,message,expected_output,time,memory"

// Result reads every case with one GET /submissions/batch.
func (j *Judge0) Result(ctx context.Context, id BatchID) (RunResult, error) {
	mode, tokens, err := decodeBatchID(id)
	if err != nil {
		return RunResult{}, err
	}
	q := url.Values{
		"tokens":         {strings.Join(tokens, ",")},
		"base64_encoded": {"true"},
		"fields":         {resultFields},
	}
	var out struct {
		Submissions []*j0Result `json:"submissions"`
	}
	if err := j.do(ctx, "result", http.MethodGet, "/submissions/batch", q, nil, &out); err != nil {
		return RunResult{}, err
	}
	byToken := make(map[string]*j0Result, len(out.Submissions))
	for _, s := range out.Submissions {
		if s != nil {
			byToken[s.Token] = s
		}
	}
	res := RunResult{Done: true, Cases: make([]CaseResult, len(tokens))}
	for i, tok := range tokens {
		s, ok := byToken[tok]
		if !ok {
			return RunResult{}, fmt.Errorf("%w: judge0 has no submission %s", ErrNotFound, tok)
		}
		c, err := caseResult(s, mode)
		if err != nil {
			return RunResult{}, err
		}
		if c.Status == StatusQueued {
			res.Done = false
		}
		res.Cases[i] = c
	}
	return res, nil
}

// Judge0 CE status IDs.
const (
	j0InQueue          = 1
	j0Processing       = 2
	j0Accepted         = 3
	j0WrongAnswer      = 4
	j0TimeLimit        = 5
	j0CompilationError = 6
	j0RuntimeFirst     = 7  // SIGSEGV
	j0RuntimeLast      = 12 // Runtime Error (Other); 8 SIGXFSZ, 9 SIGFPE, 10 SIGABRT, 11 NZEC
	j0InternalError    = 13
	j0ExecFormatError  = 14
)

func caseResult(s *j0Result, mode CompareMode) (CaseResult, error) {
	stdout, err1 := decode(s.Stdout)
	stderr, err2 := decode(s.Stderr)
	compile, err3 := decode(s.CompileOutput)
	message, err4 := decode(s.Message)
	expected, err5 := decode(s.ExpectedOutput)
	if err := errors.Join(err1, err2, err3, err4, err5); err != nil {
		return CaseResult{}, fmt.Errorf("%w: bad base64 from judge0: %w", ErrUnavailable, err)
	}
	c := CaseResult{Token: s.Token, Message: message}
	switch id := s.StatusID; {
	case id == j0InQueue || id == j0Processing:
		c.Status = StatusQueued
		return c, nil
	case id == j0Accepted || id == j0WrongAnswer:
		// Judge0's own comparison is replaced by the spec's rule, so the
		// result does not depend on the Judge0 version.
		c.Status = StatusWrongAnswer
		if OutputMatches(stdout, expected, mode) {
			c.Status = StatusAccepted
		}
	case id == j0TimeLimit:
		c.Status = StatusTimeLimitExceeded
	case id == j0CompilationError:
		c.Status = StatusCompilationError
	case id >= j0RuntimeFirst && id <= j0RuntimeLast:
		c.Status = StatusRuntimeError
	case id == j0InternalError || id == j0ExecFormatError:
		return CaseResult{}, fmt.Errorf("%w: judge0 status %d on %s: %s", ErrUnavailable, id, s.Token, message)
	default:
		return CaseResult{}, fmt.Errorf("%w: unknown judge0 status %d on %s", ErrUnavailable, id, s.Token)
	}
	if s.Time != nil {
		if sec, err := strconv.ParseFloat(*s.Time, 64); err == nil {
			c.Time = time.Duration(sec * float64(time.Second))
		}
	}
	if s.Memory != nil {
		c.MemoryKB = *s.Memory
	}
	var t1, t2, t3 bool
	c.Stdout, t1 = cut(stdout, MaxStoredOutput)
	c.Stderr, t2 = cut(stderr, MaxStoredOutput)
	c.CompileOutput, t3 = cut(compile, MaxStoredOutput)
	c.Truncated = t1 || t2 || t3
	return c, nil
}

func decode(p *string) (string, error) {
	if p == nil {
		return "", nil
	}
	// Judge0 wraps base64 at 60 columns; StdEncoding skips \r and \n.
	b, err := base64.StdEncoding.DecodeString(*p)
	return string(b), err
}

// BatchID format: "j1:<mode>:<token>,<token>,..." where mode is t (trimmed)
// or x (exact). Judge0 tokens are UUIDs, so the ID stays short.
const batchPrefix = "j1:"

func encodeBatchID(mode CompareMode, tokens []string) BatchID {
	m := "t"
	if mode == CompareExact {
		m = "x"
	}
	return BatchID(batchPrefix + m + ":" + strings.Join(tokens, ","))
}

func decodeBatchID(id BatchID) (CompareMode, []string, error) {
	rest, ok := strings.CutPrefix(string(id), batchPrefix)
	m, list, ok2 := strings.Cut(rest, ":")
	if !ok || !ok2 || (m != "t" && m != "x") || list == "" {
		return 0, nil, fmt.Errorf("%w: malformed batch ID %q", ErrNotFound, id)
	}
	tokens := strings.Split(list, ",")
	for _, t := range tokens {
		if t == "" || strings.ContainsAny(t, "&?=/ ") {
			return 0, nil, fmt.Errorf("%w: malformed batch ID %q", ErrNotFound, id)
		}
	}
	mode := CompareTrimmed
	if m == "x" {
		mode = CompareExact
	}
	return mode, tokens, nil
}

// statusError is a non-2xx answer from Judge0.
type statusError struct {
	code int
	body string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("judge0 answered %d: %s", e.code, e.body)
}

func retryable(code int) bool {
	return code >= 500 || code == http.StatusTooManyRequests || code == http.StatusRequestTimeout
}

// do sends one JSON request, retrying Judge0 errors with backoff. Errors
// wrap ErrUnavailable, or ErrInvalidRequest for a 4xx that retrying cannot fix.
func (j *Judge0) do(ctx context.Context, op, method, path string, q url.Values, in, out any) error {
	var payload []byte
	if in != nil {
		var err error
		if payload, err = json.Marshal(in); err != nil {
			return fmt.Errorf("execution: encode request: %w", err)
		}
	}
	u := *j.base
	u.Path += path
	u.RawQuery = q.Encode()

	wait := j.cfg.Backoff
	var lastErr error
	for attempt := 1; attempt <= j.cfg.MaxAttempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return fmt.Errorf("%w: %w (last error: %w)", ErrUnavailable, ctx.Err(), lastErr)
			case <-time.After(wait):
			}
			wait *= 2
		}
		start := time.Now()
		err := j.once(ctx, method, u.String(), payload, out)
		if j.cfg.Metrics != nil {
			j.cfg.Metrics.ObserveJudge0(op, time.Since(start), err)
		}
		if err == nil {
			return nil
		}
		lastErr = err
		var se *statusError
		if errors.As(err, &se) && !retryable(se.code) {
			if se.code == http.StatusUnauthorized || se.code == http.StatusForbidden {
				return fmt.Errorf("%w: check JUDGE0_API_KEY: %w", ErrUnavailable, err)
			}
			return fmt.Errorf("%w: %w", ErrInvalidRequest, err)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return fmt.Errorf("%w: %s %s failed: %w", ErrUnavailable, method, path, lastErr)
}

func (j *Judge0) once(ctx context.Context, method, target string, payload []byte, out any) error {
	select {
	case j.sem <- struct{}{}:
		defer func() { <-j.sem }()
	case <-ctx.Done():
		return ctx.Err()
	}
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if j.cfg.APIKey != "" {
		if j.rapidAPI {
			req.Header.Set("X-RapidAPI-Key", j.cfg.APIKey)
			req.Header.Set("X-RapidAPI-Host", j.base.Host)
		} else {
			req.Header.Set(j.cfg.AuthHeader, j.cfg.APIKey)
		}
	}
	resp, err := j.cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg, _ := cut(string(data), 512)
		return &statusError{code: resp.StatusCode, body: msg}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode judge0 response: %w", err)
	}
	return nil
}
