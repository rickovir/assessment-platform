// Package grading is M6 Grading and Scoring. It stores Run and Submit
// results of programming answers (code_submissions, code_case_results),
// grades them in the background through M2's CodeRunner, grades
// multiple-choice answers on the spot, and holds the scoring rules as pure
// functions.
//
// Other modules use it through Submissions (M5 creates runs and submits and
// polls them), the Grader Registry (M5 grades a module's answers when it is
// submitted) and the scoring functions (M5 and M7). M5 implements
// ScoreRecorder so a re-grade reaches the attempt totals it owns.
package grading

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/library"
)

// SubmissionID identifies a code submission (a Run or a Submit).
type SubmissionID uuid.UUID

// UUID returns the ID as a uuid.UUID, for sqlc parameters.
func (id SubmissionID) UUID() uuid.UUID { return uuid.UUID(id) }

func (id SubmissionID) String() string { return uuid.UUID(id).String() }

// MarshalText renders the ID as a UUID string in JSON.
func (id SubmissionID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// UnmarshalText parses a UUID string.
func (id *SubmissionID) UnmarshalText(b []byte) error { return (*uuid.UUID)(id).UnmarshalText(b) }

// AnswerID is M5's answers.id. M6 stores it but never reads M5's table.
type AnswerID = uuid.UUID

// Kind says which test cases a submission runs.
type Kind string

const (
	// KindRun runs the sample cases, or one custom input, for the candidate.
	KindRun Kind = "run"
	// KindSubmit runs every case; the answer's last submit is its score.
	KindSubmit Kind = "submit"
)

// Valid reports whether k is a known kind.
func (k Kind) Valid() bool { return k == KindRun || k == KindSubmit }

// Status is a submission's grading state.
type Status string

const (
	StatusQueued  Status = "queued"  // saved; a grade_submission job is waiting
	StatusRunning Status = "running" // the job is running the code
	StatusGraded  Status = "graded"  // every case has a result; Score is set
	StatusError   Status = "error"   // the sandbox could not run it; a recruiter can re-grade
)

// Done reports whether grading has finished, well or not.
func (s Status) Done() bool { return s == StatusGraded || s == StatusError }

// CaseStatus is the outcome of one test case: M2's statuses, plus ran for a
// custom input, which has no expected output to compare with.
type CaseStatus string

const (
	CaseAccepted          CaseStatus = "accepted"
	CaseWrongAnswer       CaseStatus = "wrong_answer"
	CaseTimeLimitExceeded CaseStatus = "time_limit_exceeded"
	CaseRuntimeError      CaseStatus = "runtime_error"
	CaseCompilationError  CaseStatus = "compilation_error"
	CaseRan               CaseStatus = "ran"
)

// Limits on candidate input and on Run (main tab, Run vs Submit).
const (
	MaxSourceBytes   = 64 * 1024  // as M2 accepts
	MaxCustomStdin   = 256 * 1024 // as M3 allows for a test case's stdin
	MaxRunsPerAnswer = 10
	RunInterval      = 5 * time.Second
)

// Submission is one Run or Submit and, once graded, its case results.
type Submission struct {
	ID          SubmissionID       `json:"id"`
	AnswerID    AnswerID           `json:"answer_id"`
	QuestionID  library.QuestionID `json:"question_id"`
	LanguageID  library.LanguageID `json:"language_id"`
	Kind        Kind               `json:"kind"`
	Source      string             `json:"source"`
	CustomStdin *string            `json:"custom_stdin"`
	Status      Status             `json:"status"`
	// Score is the sum of the weights of passed cases; MaxScore the sum of
	// the weights of the cases run. Both are nil until graded.
	Score     *float64     `json:"score"`
	MaxScore  *float64     `json:"max_score"`
	Error     *string      `json:"error"`
	Revision  int          `json:"revision"`
	GradedAt  *time.Time   `json:"graded_at"`
	CreatedAt time.Time    `json:"created_at"`
	Cases     []CaseResult `json:"cases"`

	batchID string
}

// CaseResult is the outcome of one case, in run order.
type CaseResult struct {
	// TestCaseID is the M3 test case as it was when graded; nil for a
	// custom input. M3 gives cases new IDs when they are replaced.
	TestCaseID    *uuid.UUID `json:"test_case_id"`
	Position      int        `json:"position"`
	IsSample      bool       `json:"is_sample"`
	Weight        float64    `json:"weight"`
	Status        CaseStatus `json:"status"`
	Passed        bool       `json:"passed"`
	TimeMs        int        `json:"time_ms"`
	MemoryKB      int        `json:"memory_kb"`
	Stdout        string     `json:"stdout"`
	Stderr        string     `json:"stderr"`
	CompileOutput string     `json:"compile_output"`
	Message       string     `json:"message"`
	Truncated     bool       `json:"truncated"`
	Judge0Token   string     `json:"-"`
}

// CandidateView is what a candidate may see of a submission: a hidden
// case keeps its status, time and memory but never its output or message,
// which could reveal its input.
func (s Submission) CandidateView() Submission {
	out := s
	out.Cases = make([]CaseResult, len(s.Cases))
	for i, c := range s.Cases {
		if !c.IsSample {
			c.Stdout, c.Stderr, c.Message = "", "", ""
		}
		out.Cases[i] = c
	}
	return out
}

// NewSubmission is what M5 sends for a Run or a Submit.
type NewSubmission struct {
	AnswerID   AnswerID
	QuestionID library.QuestionID
	LanguageID library.LanguageID
	Source     string
	Kind       Kind
	// CustomStdin replaces the sample cases of a Run with one input whose
	// output is shown, not compared. Not allowed on a Submit.
	CustomStdin *string
}

// Submissions is M6's contract for M5 (Modules tab, Shared contracts).
// Every method is scoped to identity.CompanyFromContext.
type Submissions interface {
	// Create checks and saves a Run or Submit and queues its grading in the
	// same transaction. A Run over the limits returns apperr rate_limited.
	Create(ctx context.Context, in NewSubmission) (Submission, error)
	// Get returns a submission with its case results (Cases is empty until
	// graded). Give candidates Submission.CandidateView().
	Get(ctx context.Context, id SubmissionID) (Submission, error)
	// Latest returns the answer's newest submission of kind, or not_found.
	Latest(ctx context.Context, answerID AnswerID, kind Kind) (Submission, error)
}

// GradedSubmission tells M5 that a Submit reached a final state: graded
// for the first time, graded again after a re-grade, or failed.
type GradedSubmission struct {
	SubmissionID SubmissionID
	AnswerID     AnswerID
	QuestionID   library.QuestionID
	Status       Status  // graded or error
	Score        float64 // 0 when Status is error
	MaxScore     float64 // the question's max score at grading time
	Revision     int     // 1 for the first grading, more after re-grades
}

// ScoreRecorder is implemented by M5 (runner), which owns answers,
// module_attempts and attempts. M6 calls it, in the submission's company
// scope, after every Submit reaches graded or error, including after a
// re-grade. M5 must:
//   - ignore it unless SubmissionID is the answer's latest Submit (the last
//     submit counts);
//   - set answers.score to Score;
//   - when the module attempt is already submitted, recompute the module
//     score with ScoreModule and the attempt total with ScoreTest;
//   - be idempotent: a retried job may call it twice for one Revision.
//
// An error makes the grading job retry the call (not the code run).
type ScoreRecorder interface {
	SubmissionGraded(ctx context.Context, g GradedSubmission) error
}

// Answer is one answer as a Grader needs it. M5 builds it from its answers
// row: the chosen option for multiple choice, the latest Submit for code.
type Answer struct {
	ID AnswerID
	// SelectedOptionID is the chosen option; nil when left blank.
	SelectedOptionID *library.OptionID
	// SubmissionID is the answer's latest Submit; nil when never submitted.
	SubmissionID *SubmissionID
}
