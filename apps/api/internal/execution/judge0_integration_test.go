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

// TestJudge0Behaviour checks, on a real Judge0, the behaviour M3 and M6
// rely on: compare modes, per-question CPU and memory overrides, crashes,
// output cutting, partial passes, a full batch and an unknown language.
// Like the spike, it runs only when JUDGE0_URL is set.
func TestJudge0Behaviour(t *testing.T) {
	base := os.Getenv("JUDGE0_URL")
	if base == "" {
		t.Skip("JUDGE0_URL is not set")
	}
	j, err := execution.NewJudge0(execution.Judge0Config{BaseURL: base, APIKey: os.Getenv("JUDGE0_API_KEY")})
	require.NoError(t, err)

	tc := func(in, out string) execution.TestCase { return execution.TestCase{Stdin: in, ExpectedOutput: out} }
	var twenty []execution.TestCase
	for i := range execution.MaxCases {
		twenty = append(twenty, tc(fmt.Sprint(i), fmt.Sprint(i*i)))
	}
	const (
		alloc300MB = "x = bytearray(300 * 1024 * 1024)\nprint(len(x))\n"
		busy3s     = "import time\nt = time.time()\nwhile time.time() - t < 3:\n    pass\nprint('done')\n"
		goSquare   = "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tvar n int\n\tfmt.Scan(&n)\n\tfmt.Println(n * n)\n}\n"
		goReverse  = "package main\n\nimport (\n\t\"bufio\"\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() {\n\ts := bufio.NewScanner(os.Stdin)\n\tvar l []string\n\tfor s.Scan() {\n\t\tl = append(l, s.Text())\n\t}\n\tfor i := len(l) - 1; i >= 0; i-- {\n\t\tfmt.Println(l[i])\n\t}\n}\n"
		goPanic    = "package main\n\nimport \"os\"\n\nfunc main() {\n\ta := []int{}\n\t_ = a[len(os.Args)+5]\n}\n"
		jsDouble   = "const n = +require('fs').readFileSync(0, 'utf8');\nconsole.log(n * 2);\n"
	)
	A, WA, TLE, RE := execution.StatusAccepted, execution.StatusWrongAnswer, execution.StatusTimeLimitExceeded, execution.StatusRuntimeError

	tests := []struct {
		name   string
		req    execution.RunRequest
		want   []execution.Status
		stderr string // expected substring of the first case's stderr
	}{
		{"trimmed compare ignores trailing spaces", execution.RunRequest{LanguageID: langPython, Source: "print('hello   ')\nprint()\n", Cases: []execution.TestCase{tc("", "hello")}}, []execution.Status{A}, ""},
		{"exact compare counts trailing spaces", execution.RunRequest{LanguageID: langPython, Source: "print('hello   ')\n", Compare: execution.CompareExact, Cases: []execution.TestCase{tc("", "hello\n")}}, []execution.Status{WA}, ""},
		{"multi-line input", execution.RunRequest{LanguageID: langGo, Source: goReverse, Cases: []execution.TestCase{tc("a\nb\nc\n", "c\nb\na\n")}}, []execution.Status{A}, ""},
		{"default 64 MB memory limit", execution.RunRequest{LanguageID: langPython, Source: alloc300MB, Cases: []execution.TestCase{tc("", "314572800")}}, []execution.Status{RE}, ""},
		{"memory override 512 MB", execution.RunRequest{LanguageID: langPython, Source: alloc300MB, Limits: execution.Limits{MemoryKB: execution.MaxMemoryKB}, Cases: []execution.TestCase{tc("", "314572800")}}, []execution.Status{A}, ""},
		{"default 2 s CPU limit", execution.RunRequest{LanguageID: langPython, Source: busy3s, Cases: []execution.TestCase{tc("", "done")}}, []execution.Status{TLE}, ""},
		{"CPU override 6 s", execution.RunRequest{LanguageID: langPython, Source: busy3s, Limits: execution.Limits{CPUTime: 6 * time.Second}, Cases: []execution.TestCase{tc("", "done")}}, []execution.Status{A}, ""},
		{"unicode output", execution.RunRequest{LanguageID: langJavaScript, Source: "console.log('Halo dunia 👋 ñ 日本');\n", Cases: []execution.TestCase{tc("", "Halo dunia 👋 ñ 日本")}}, []execution.Status{A}, ""},
		{"python exception", execution.RunRequest{LanguageID: langPython, Source: "print(1 // int(input()))\n", Cases: []execution.TestCase{tc("0", "")}}, []execution.Status{RE}, "ZeroDivisionError"},
		{"go panic", execution.RunRequest{LanguageID: langGo, Source: goPanic, Cases: []execution.TestCase{tc("", "")}}, []execution.Status{RE}, "index out of range"},
		{"partial pass", execution.RunRequest{LanguageID: langJavaScript, Source: jsDouble, Cases: []execution.TestCase{tc("1", "2"), tc("2", "4"), tc("3", "7"), tc("4", "8"), tc("5", "11")}}, []execution.Status{A, A, WA, A, WA}, ""},
		{"full batch", execution.RunRequest{LanguageID: langGo, Source: goSquare, Cases: twenty}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res := grade(t, j, tt.req, 90*time.Second)
			require.Len(t, res.Cases, len(tt.req.Cases))
			for i, c := range res.Cases {
				want := A
				if tt.want != nil {
					want = tt.want[i]
				}
				assert.Equal(t, want, c.Status, "case %d: stdout %q stderr %q message %q", i, c.Stdout, c.Stderr, c.Message)
			}
			if tt.stderr != "" {
				assert.Contains(t, res.Cases[0].Stderr, tt.stderr)
			}
		})
	}

	t.Run("long output is graded in full and stored cut", func(t *testing.T) {
		t.Parallel()
		res := grade(t, j, execution.RunRequest{LanguageID: langPython, Source: "print('x' * 9000)\n", Cases: []execution.TestCase{tc("", strings.Repeat("x", 9000))}}, 90*time.Second)
		c := res.Cases[0]
		assert.Equal(t, A, c.Status)
		assert.Len(t, c.Stdout, execution.MaxStoredOutput)
		assert.True(t, c.Truncated)
	})

	t.Run("unknown language is an invalid request", func(t *testing.T) {
		t.Parallel()
		_, err := j.Submit(context.Background(), execution.RunRequest{LanguageID: 9999, Source: "x", Cases: []execution.TestCase{tc("", "")}})
		require.ErrorIs(t, err, execution.ErrInvalidRequest)
		assert.NotErrorIs(t, err, execution.ErrUnavailable)
	})
}
