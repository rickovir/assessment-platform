package execution_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/execution"
)

// Judge0 CE language IDs used by the spike. In the product they come from
// M3's languages table.
const (
	langGo         = 60 // Go 1.13.5
	langJavaScript = 63 // JavaScript (Node.js 12.14.0)
	langPython     = 71 // Python 3.8.1
)

// TestJudge0Spike is the roadmap's M2 spike: grade a Python, a JavaScript
// and a Go submission on a real Judge0. It runs only when JUDGE0_URL is set
// (JUDGE0_API_KEY too, if that Judge0 needs one), for example:
//
//	JUDGE0_URL=https://judge0-ce.p.rapidapi.com JUDGE0_API_KEY=... go test -run Spike -v ./internal/execution
func TestJudge0Spike(t *testing.T) {
	base := os.Getenv("JUDGE0_URL")
	if base == "" {
		t.Skip("JUDGE0_URL is not set")
	}
	j, err := execution.NewJudge0(execution.Judge0Config{BaseURL: base, APIKey: os.Getenv("JUDGE0_API_KEY")})
	require.NoError(t, err)

	// Ten cases: sum two numbers.
	var cases []execution.TestCase
	for i := range 10 {
		a, b := i*7, i*i-3
		cases = append(cases, execution.TestCase{Stdin: fmt.Sprintf("%d %d\n", a, b), ExpectedOutput: fmt.Sprintf("%d\n", a+b)})
	}

	solutions := []struct {
		name string
		lang int
		src  string
	}{
		{"python", langPython, "a, b = map(int, input().split())\nprint(a + b)\n"},
		{"javascript", langJavaScript, "const [a, b] = require('fs').readFileSync(0, 'utf8').trim().split(/\\s+/).map(Number);\nconsole.log(a + b);\n"},
		{"go", langGo, "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tvar a, b int\n\tfmt.Scan(&a, &b)\n\tfmt.Println(a + b)\n}\n"},
	}
	for _, s := range solutions {
		// One at a time, so each timing reflects one submission.
		t.Run(s.name+" grades 10 cases under 10 s", func(t *testing.T) {
			res := grade(t, j, execution.RunRequest{LanguageID: s.lang, Source: s.src, Cases: cases}, 10*time.Second)
			require.Len(t, res.Cases, 10)
			for i, c := range res.Cases {
				assert.Equal(t, execution.StatusAccepted, c.Status, "case %d: stdout %q stderr %q compile %q", i, c.Stdout, c.Stderr, c.CompileOutput)
				assert.NotEmpty(t, c.Token)
			}
		})
	}

	failures := []struct {
		name string
		lang int
		src  string
		want execution.Status
	}{
		{"wrong answer", langPython, "print(0)\n", execution.StatusWrongAnswer},
		{"time limit", langPython, "while True:\n    pass\n", execution.StatusTimeLimitExceeded},
		{"runtime error", langJavaScript, "throw new Error('boom');\n", execution.StatusRuntimeError},
		{"compilation error", langGo, "package main\n\nfunc main() { nope }\n", execution.StatusCompilationError},
	}
	for _, f := range failures {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			res := grade(t, j, execution.RunRequest{LanguageID: f.lang, Source: f.src, Cases: cases[1:2]}, 30*time.Second)
			c := res.Cases[0]
			assert.Equal(t, f.want, c.Status, "stdout %q stderr %q compile %q message %q", c.Stdout, c.Stderr, c.CompileOutput, c.Message)
			if f.want == execution.StatusCompilationError {
				assert.True(t, strings.TrimSpace(c.CompileOutput) != "", "compiler output is kept")
			}
		})
	}
}

func grade(t *testing.T, r execution.CodeRunner, req execution.RunRequest, within time.Duration) execution.RunResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	start := time.Now()
	id, err := r.Submit(ctx, req)
	require.NoError(t, err)
	res, err := execution.Wait(ctx, r, id, 500*time.Millisecond)
	require.NoError(t, err, "not graded within %s", within)
	t.Logf("graded %d cases in %s", len(res.Cases), time.Since(start).Round(time.Millisecond))
	return res
}
