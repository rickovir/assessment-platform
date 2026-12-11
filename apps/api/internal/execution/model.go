// Package execution is M2 Code Execution: it runs candidate code in a
// Judge0 sandbox and reports a result per test case. Other modules use it
// only through CodeRunner. Only the worker builds a Judge0 runner, so
// candidate code never runs on, or is sent from, the API servers.
//
// M2 owns no tables. A BatchID carries everything Result needs, and the
// caller (M6) stores the per-case results it gets back.
package execution

import (
	"errors"
	"strings"
	"time"
)

// Spec defaults for one run of one test case.
const (
	DefaultCPUTime  = 2 * time.Second
	DefaultWallTime = 5 * time.Second
	DefaultMemoryKB = 64 * 1024 // 64 MB

	// MaxSourceBytes is the largest source a candidate may submit (64 KB).
	MaxSourceBytes = 64 * 1024
	// MaxOutputKB caps what a program may write (1 MB), through Judge0's
	// max_file_size; going over it ends the run as a runtime error.
	MaxOutputKB = 1024
	// MaxStoredOutput is how much stdout, stderr and compiler output a
	// CaseResult keeps (4 KB each).
	MaxStoredOutput = 4 * 1024
	// MaxCases is Judge0's default batch size limit.
	MaxCases = 20

	// Upper bounds a question override may not exceed (Judge0 CE defaults).
	MaxCPUTime  = 15 * time.Second
	MaxWallTime = 20 * time.Second
	MaxMemoryKB = 512 * 1024
)

// Errors returned by CodeRunner. Use errors.Is.
var (
	// ErrInvalidRequest means the request can never succeed as sent: no
	// cases, source too large, an unknown language. Do not retry it.
	ErrInvalidRequest = errors.New("execution: invalid run request")
	// ErrUnavailable means Judge0 failed (network, 5xx, rate limit, or an
	// internal error on a case). The grading job may retry; after its last
	// attempt the submission is marked error for a recruiter re-grade.
	ErrUnavailable = errors.New("execution: judge0 unavailable")
	// ErrNotFound means the BatchID is unknown to the runner.
	ErrNotFound = errors.New("execution: batch not found")
)

// RunRequest is one program run against a list of test cases. All cases run
// with the same language, source and limits.
type RunRequest struct {
	// LanguageID is the Judge0 language ID (M3's languages.judge0_id).
	LanguageID int
	Source     string
	Cases      []TestCase
	// Limits overrides the defaults; zero fields keep the default.
	Limits Limits
	// Compare decides Accepted vs Wrong Answer. The zero value trims
	// trailing whitespace on each line and at the end.
	Compare CompareMode
}

// TestCase is one stdin and the stdout it should produce.
type TestCase struct {
	Stdin          string
	ExpectedOutput string
}

// Limits for each case of a run. A question may override CPU time and
// memory; WallTime follows CPUTime when only CPUTime is raised.
type Limits struct {
	CPUTime  time.Duration
	WallTime time.Duration
	MemoryKB int
}

// CompareMode chooses how stdout is compared with the expected output.
type CompareMode int

const (
	// CompareTrimmed ignores trailing whitespace on each line and at the end.
	CompareTrimmed CompareMode = iota
	// CompareExact needs byte-for-byte equal output.
	CompareExact
)

// BatchID names a submitted run. It is opaque to callers but safe to store
// (a short string, under 1 KB for MaxCases cases).
type BatchID string

// Status of one test case.
type Status string

const (
	StatusQueued            Status = "queued" // not finished; only while Done is false
	StatusAccepted          Status = "accepted"
	StatusWrongAnswer       Status = "wrong_answer"
	StatusTimeLimitExceeded Status = "time_limit_exceeded"
	StatusRuntimeError      Status = "runtime_error"
	StatusCompilationError  Status = "compilation_error"
)

// Passed reports whether the case earns its weight.
func (s Status) Passed() bool { return s == StatusAccepted }

// RunResult is the state of a batch. Cases are in RunRequest order.
type RunResult struct {
	// Done is false while any case is still queued or running.
	Done  bool
	Cases []CaseResult
}

// CaseResult is the outcome of one test case.
type CaseResult struct {
	// Token is Judge0's submission token (code_case_results.judge0_token).
	Token    string
	Status   Status
	Time     time.Duration // CPU time used
	MemoryKB int
	// Stdout, Stderr and CompileOutput are cut to MaxStoredOutput bytes
	// on a UTF-8 boundary; Truncated is set when any of them was cut.
	Stdout        string
	Stderr        string
	CompileOutput string
	Truncated     bool
	// Message is Judge0's note on the run, such as the signal that ended it.
	Message string
}

// normalize applies defaults and checks the request. It never changes req.
func (req RunRequest) normalize() (RunRequest, error) {
	switch {
	case req.LanguageID <= 0:
		return req, invalid("language ID is required")
	case strings.TrimSpace(req.Source) == "":
		return req, invalid("source is empty")
	case len(req.Source) > MaxSourceBytes:
		return req, invalid("source is larger than 64 KB")
	case len(req.Cases) == 0:
		return req, invalid("at least one test case is required")
	case len(req.Cases) > MaxCases:
		return req, invalid("at most 20 test cases per run")
	case req.Compare != CompareTrimmed && req.Compare != CompareExact:
		return req, invalid("unknown compare mode")
	}
	l := req.Limits
	if l.CPUTime == 0 {
		l.CPUTime = DefaultCPUTime
	}
	if l.MemoryKB == 0 {
		l.MemoryKB = DefaultMemoryKB
	}
	if l.WallTime == 0 {
		l.WallTime = max(DefaultWallTime, min(2*l.CPUTime, MaxWallTime))
	}
	switch {
	case l.CPUTime < 0 || l.CPUTime > MaxCPUTime:
		return req, invalid("CPU time limit must be between 0 and 15 s")
	case l.WallTime < l.CPUTime || l.WallTime > MaxWallTime:
		return req, invalid("wall time limit must be at least the CPU limit and at most 20 s")
	case l.MemoryKB < 0 || l.MemoryKB > MaxMemoryKB:
		return req, invalid("memory limit must be between 0 and 512 MB")
	}
	req.Limits = l
	return req, nil
}

type invalidError struct{ msg string }

func (e *invalidError) Error() string { return "execution: " + e.msg }
func (e *invalidError) Unwrap() error { return ErrInvalidRequest }

func invalid(msg string) error { return &invalidError{msg} }
