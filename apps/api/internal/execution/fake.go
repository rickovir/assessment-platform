package execution

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// FakeRunner is a CodeRunner with scripted results, for tests in M3, M6 and
// elsewhere. It never runs code. The zero value is ready to use: every case
// is Accepted and echoes its expected output.
//
// It checks requests like the Judge0 runner does, so a request that the
// real runner refuses also fails here with ErrInvalidRequest.
type FakeRunner struct {
	// Script returns the result for a request. Nil means AllAccepted.
	Script func(RunRequest) RunResult
	// PendingPolls makes Result return Done=false this many times per
	// batch before the scripted result.
	PendingPolls int
	// SubmitErr and ResultErr, when set, are returned instead.
	SubmitErr error
	ResultErr error

	mu        sync.Mutex
	submitted []RunRequest
	batches   map[BatchID]*fakeBatch
}

type fakeBatch struct {
	result RunResult
	polls  int
}

var _ CodeRunner = (*FakeRunner)(nil)

// Submit records req and returns a new batch ID.
func (f *FakeRunner) Submit(_ context.Context, req RunRequest) (BatchID, error) {
	if f.SubmitErr != nil {
		return "", f.SubmitErr
	}
	norm, err := req.normalize()
	if err != nil {
		return "", err
	}
	script := f.Script
	if script == nil {
		script = AllAccepted
	}
	res := script(norm)
	res.Done = true

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.batches == nil {
		f.batches = map[BatchID]*fakeBatch{}
	}
	f.submitted = append(f.submitted, norm)
	id := BatchID(fmt.Sprintf("fake:%d", len(f.submitted)))
	f.batches[id] = &fakeBatch{result: res}
	return id, nil
}

// Result returns the scripted result, after PendingPolls not-done answers.
func (f *FakeRunner) Result(_ context.Context, id BatchID) (RunResult, error) {
	if f.ResultErr != nil {
		return RunResult{}, f.ResultErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.batches[id]
	if !ok {
		return RunResult{}, fmt.Errorf("%w: %q", ErrNotFound, id)
	}
	if b.polls < f.PendingPolls {
		b.polls++
		pending := make([]CaseResult, len(b.result.Cases))
		for i, c := range b.result.Cases {
			pending[i] = CaseResult{Token: c.Token, Status: StatusQueued}
		}
		return RunResult{Done: false, Cases: pending}, nil
	}
	return b.result, nil
}

// Submitted returns every request Submit accepted, with defaults applied.
func (f *FakeRunner) Submitted() []RunRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]RunRequest(nil), f.submitted...)
}

// AllAccepted is the default script: every case passes and prints its
// expected output.
func AllAccepted(req RunRequest) RunResult {
	res := RunResult{Done: true, Cases: make([]CaseResult, len(req.Cases))}
	for i, c := range req.Cases {
		res.Cases[i] = fakeCase(i, StatusAccepted)
		res.Cases[i].Stdout, _ = cut(c.ExpectedOutput, MaxStoredOutput)
	}
	return res
}

// Statuses returns a script that gives case i the status statuses[i]
// (cases past the end get the last status). Accepted cases print their
// expected output; a compilation error fills CompileOutput.
func Statuses(statuses ...Status) func(RunRequest) RunResult {
	return func(req RunRequest) RunResult {
		res := RunResult{Done: true, Cases: make([]CaseResult, len(req.Cases))}
		for i, c := range req.Cases {
			s := StatusAccepted
			if len(statuses) > 0 {
				s = statuses[min(i, len(statuses)-1)]
			}
			cr := fakeCase(i, s)
			switch s {
			case StatusAccepted:
				cr.Stdout, _ = cut(c.ExpectedOutput, MaxStoredOutput)
			case StatusWrongAnswer:
				cr.Stdout = "wrong\n"
			case StatusRuntimeError:
				cr.Stderr = "fake runtime error\n"
			case StatusCompilationError:
				cr.CompileOutput = "fake compilation error\n"
			case StatusTimeLimitExceeded:
				cr.Time = req.Limits.CPUTime
			}
			res.Cases[i] = cr
		}
		return res
	}
}

func fakeCase(i int, s Status) CaseResult {
	return CaseResult{
		Token:    fmt.Sprintf("fake-token-%d", i+1),
		Status:   s,
		Time:     10 * time.Millisecond,
		MemoryKB: 1024,
	}
}
