package execution

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// CodeRunner is M2's shared contract (Modules tab, Shared contracts).
// Submit starts a run and returns at once; Result reports its state and
// returns Done=false while any case is still running. A wrong answer is a
// result, never an error.
type CodeRunner interface {
	Submit(ctx context.Context, req RunRequest) (BatchID, error)
	Result(ctx context.Context, id BatchID) (RunResult, error)
}

// Wait polls r every interval until the batch is done or ctx ends.
func Wait(ctx context.Context, r CodeRunner, id BatchID, interval time.Duration) (RunResult, error) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		res, err := r.Result(ctx, id)
		if err != nil || res.Done {
			return res, err
		}
		select {
		case <-ctx.Done():
			return res, ctx.Err()
		case <-t.C:
		}
	}
}

// OutputMatches reports whether got matches want under mode.
func OutputMatches(got, want string, mode CompareMode) bool {
	if mode == CompareExact {
		return got == want
	}
	return trimOutput(got) == trimOutput(want)
}

// trimOutput drops trailing whitespace on every line and at the end, and
// treats \r\n as \n.
func trimOutput(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\r\f\v")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// cut returns s shortened to at most n bytes on a UTF-8 boundary, and
// whether it was shortened.
func cut(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	s = s[:n]
	// Drop the start of a rune split by the cut. Bytes that are not UTF-8
	// at all are kept as they are.
	for i := len(s) - 1; i >= 0 && i >= len(s)-utf8.UTFMax+1; i-- {
		if utf8.RuneStart(s[i]) {
			if !utf8.FullRuneInString(s[i:]) {
				s = s[:i]
			}
			break
		}
	}
	return s, true
}
