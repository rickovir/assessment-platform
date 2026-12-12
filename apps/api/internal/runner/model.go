// Package runner is M5 Candidate Runner: everything a candidate does from
// opening their link to finishing the test. It owns attempts,
// module_attempts, answers and idempotency_keys.
//
// A candidate's link token is exchanged for an attempt-session cookie
// (session.go). Every candidate request is then scoped with
// identity.WithCompany to the invitation's company, so the readers of other
// modules (M3 questions, M4 tests, M6 submissions) work unchanged.
//
// The server owns every timer (FR-10): a module attempt stores its deadline,
// answers are accepted until the deadline plus Grace, and a module past that
// is submitted automatically, either by the next candidate request or by the
// finalize_attempt job scheduled for that moment.
//
// M7 reads attempts through AttemptReader. M6 reports graded submits
// through grading.ScoreRecorder, which *Service implements.
package runner

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/tests"
)

// Grace is how long after a module's deadline answers are still accepted,
// so a save sent in the last second over a slow network is not lost.
const Grace = 5 * time.Second

// MaxTimeSpentSec caps the time a client reports on one question (a day).
const MaxTimeSpentSec = 24 * 60 * 60

// AttemptID identifies an attempt (attempts.id).
type AttemptID uuid.UUID

// UUID returns the ID as a uuid.UUID, for sqlc parameters.
func (id AttemptID) UUID() uuid.UUID { return uuid.UUID(id) }

func (id AttemptID) String() string { return uuid.UUID(id).String() }

// MarshalText renders the ID as a UUID string in JSON.
func (id AttemptID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// AttemptStatus is where an attempt is.
type AttemptStatus string

const (
	AttemptInProgress AttemptStatus = "in_progress"
	AttemptFinished   AttemptStatus = "finished"
)

// FinishReason says why an attempt finished.
type FinishReason string

const (
	FinishCandidate    FinishReason = "candidate"     // the candidate pressed Finish
	FinishAllSubmitted FinishReason = "all_submitted" // the last module was submitted
	FinishDeadline     FinishReason = "deadline"      // the test's deadline passed
)

// SubmitReason says why a module attempt was submitted.
type SubmitReason string

const (
	SubmitCandidate    SubmitReason = "candidate"     // the candidate pressed Submit
	SubmitTimeUp       SubmitReason = "time_up"       // its deadline plus Grace passed
	SubmitTestFinished SubmitReason = "test_finished" // the attempt finished while it was open
	SubmitNotStarted   SubmitReason = "not_started"   // never opened; recorded at finish
)

// ModuleState is a test module as the candidate's module list shows it.
type ModuleState string

const (
	ModuleNotStarted ModuleState = "not_started"
	ModuleInProgress ModuleState = "in_progress"
	ModuleSubmitted  ModuleState = "submitted"
)

// ---------- candidate views ----------

// Session is what GET /c/{token} returns: the test, the candidate and the
// attempt's state.
type Session struct {
	Test       SessionTest      `json:"test"`
	Candidate  SessionCandidate `json:"candidate"`
	Attempt    AttemptState     `json:"attempt"`
	ServerTime time.Time        `json:"server_time"`
}

// SessionTest is the test as the landing page shows it.
type SessionTest struct {
	Name       string    `json:"name"`
	Intro      string    `json:"intro"`
	DeadlineAt time.Time `json:"deadline_at"`
	Sequential bool      `json:"sequential"`
}

// SessionCandidate is who the link belongs to.
type SessionCandidate struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// AttemptState is the attempt and its modules, in test order.
type AttemptState struct {
	ID         AttemptID     `json:"id"`
	Status     AttemptStatus `json:"status"`
	StartedAt  time.Time     `json:"started_at"`
	FinishedAt *time.Time    `json:"finished_at"`
	Modules    []ModuleSlot  `json:"modules"`
	ServerTime time.Time     `json:"server_time"`
}

// ModuleSlot is one test module on the candidate's module list. Scores are
// not shown to candidates.
type ModuleSlot struct {
	ID            tests.TestModuleID `json:"id"`
	Position      int                `json:"position"`
	Name          string             `json:"name"`
	Type          library.ModuleType `json:"type"`
	Intro         string             `json:"intro"`
	QuestionCount int                `json:"question_count"`
	TimeLimitSec  int                `json:"time_limit_sec"`
	State         ModuleState        `json:"state"`
	// CanStart is false while another module is open, before the earlier
	// modules of a sequential test are submitted, or once submitted.
	CanStart    bool       `json:"can_start"`
	StartedAt   *time.Time `json:"started_at"`
	DeadlineAt  *time.Time `json:"deadline_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
}

// ModuleRun is an open module: its questions in the candidate's order, the
// saved answers and the server's deadline (GET /c/modules/{id}).
type ModuleRun struct {
	Module     ModuleSlot         `json:"module"`
	Questions  []Question         `json:"questions"`
	Answers    []SavedAnswer      `json:"answers"`
	Languages  []library.Language `json:"languages"` // allowed languages, programming only
	ServerTime time.Time          `json:"server_time"`
	GraceSec   int                `json:"grace_sec"`
}

// Question is a question as the candidate sees it: never the correct
// option, explanation, reference solution or hidden cases.
type Question struct {
	ID              library.QuestionID        `json:"id"`
	Type            library.ModuleType        `json:"type"`
	Body            string                    `json:"body"`
	ImageURL        *string                   `json:"image_url"`
	MaxScore        float64                   `json:"max_score"`
	Options         []library.CandidateOption `json:"options"`
	StarterCode     map[string]string         `json:"starter_code"`
	Samples         []library.SampleCase      `json:"samples"`
	HiddenCaseCount int                       `json:"hidden_case_count"`
	CPUTimeMs       int                       `json:"cpu_time_ms"`
	MemoryKB        int                       `json:"memory_kb"`
}

// Response is a saved answer: an option, or code in a language.
type Response struct {
	OptionID   *library.OptionID   `json:"option_id,omitempty"`
	LanguageID *library.LanguageID `json:"language_id,omitempty"`
	Source     *string             `json:"source,omitempty"`
}

// SavedAnswer is an answer as the candidate sees it after a refresh.
type SavedAnswer struct {
	QuestionID   library.QuestionID `json:"question_id"`
	Response     Response           `json:"response"`
	TimeSpentSec int                `json:"time_spent_sec"`
	UpdatedAt    time.Time          `json:"updated_at"`
	// LastRunID and LastSubmitID let the runner show the latest results.
	LastRunID    *grading.SubmissionID `json:"last_run_id"`
	LastSubmitID *grading.SubmissionID `json:"last_submit_id"`
}

// SaveAnswer is the body of PUT /c/answers/{questionId}.
type SaveAnswer struct {
	Response     Response `json:"response"`
	TimeSpentSec int      `json:"time_spent_sec"`
}

// CodeRequest is the body of a Run or a Submit.
type CodeRequest struct {
	LanguageID  library.LanguageID `json:"language_id"`
	Source      string             `json:"source"`
	CustomStdin *string            `json:"custom_stdin"` // run only
}

// ---------- M7 views (AttemptReader) ----------

// AttemptReader is M5's read contract for M7 (Modules tab, Shared
// contracts). Both methods are scoped to identity.CompanyFromContext.
type AttemptReader interface {
	// Attempt returns one attempt with its modules and answers; not_found
	// for another company's attempt.
	Attempt(ctx context.Context, id AttemptID) (AttemptRecord, error)
	// ForTest returns a test's attempts, oldest first, with module scores
	// but without answers.
	ForTest(ctx context.Context, testID tests.TestID) ([]AttemptRecord, error)
}

// AttemptRecord is an attempt as recruiters see it.
type AttemptRecord struct {
	ID           AttemptID          `json:"id"`
	InvitationID tests.InvitationID `json:"invitation_id"`
	TestID       tests.TestID       `json:"test_id"`
	Status       AttemptStatus      `json:"status"`
	StartedAt    time.Time          `json:"started_at"`
	FinishedAt   *time.Time         `json:"finished_at"`
	FinishReason *FinishReason      `json:"finish_reason"`
	// Totals are set once finished (grading.ScoreTest); a re-grade updates them.
	TotalEarned   *float64       `json:"total_earned"`
	TotalPossible *float64       `json:"total_possible"`
	TotalScore    *float64       `json:"total_score"` // percent
	Passed        *bool          `json:"passed"`
	Modules       []ModuleRecord `json:"modules"`
}

// ModuleRecord is one module attempt for recruiters.
type ModuleRecord struct {
	ID            uuid.UUID            `json:"id"`
	TestModuleID  tests.TestModuleID   `json:"test_module_id"`
	StartedAt     *time.Time           `json:"started_at"`
	DeadlineAt    *time.Time           `json:"deadline_at"`
	SubmittedAt   *time.Time           `json:"submitted_at"`
	SubmitReason  *SubmitReason        `json:"submit_reason"`
	QuestionOrder []library.QuestionID `json:"question_order"`
	Earned        *float64             `json:"earned"`
	MaxScore      *float64             `json:"max_score"`
	Score         *float64             `json:"score"` // percent
	Passed        *bool                `json:"passed"`
	Answers       []AnswerRecord       `json:"answers"` // empty in ForTest
}

// Modules in ModuleRecord come in the order they were started, then the
// ones recorded at finish; match them to the test with TestModuleID.

// AnswerRecord is one answer for recruiters. For code, M7 reads the runs
// and submits from M6 with grading.Submissions.Latest(ID, KindSubmit).
type AnswerRecord struct {
	ID           grading.AnswerID   `json:"id"`
	QuestionID   library.QuestionID `json:"question_id"`
	Response     Response           `json:"response"`
	Score        *float64           `json:"score"`
	TimeSpentSec int                `json:"time_spent_sec"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

func decodeResponse(raw []byte) Response {
	var r Response
	_ = json.Unmarshal(raw, &r) // stored by us; an unreadable value is a blank answer
	return r
}
