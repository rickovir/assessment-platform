// Package results is M7 Results and Review: what a recruiter sees after
// candidates take a test. It lists a test's attempts with their scores,
// opens one attempt with every answer, code submission and integrity event,
// stores the recruiter's rating and notes (attempt_reviews, the only table
// it owns) and exports the list as CSV.
//
// It writes nothing anywhere else. Attempts come from M5's
// runner.AttemptReader, tests and candidates from M4, questions and correct
// answers from M3's QuestionReader, code runs and submits from M6's
// Submissions and integrity events from M8's Timeline.
package results

import (
	"context"
	"time"

	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/runner"
	"github.com/assessment-platform/api/internal/tests"
)

// MaxNotes is the longest note a recruiter may save, in characters.
const MaxNotes = 10000

// ---------- what M7 uses ----------

// Tests is what M7 reads from M4 (*tests.Service): a test with its modules
// and the candidates behind its invitations. Company-scoped.
type Tests interface {
	GetTest(ctx context.Context, id tests.TestID) (tests.TestDetail, error)
	ListInvitations(ctx context.Context, testID tests.TestID, f tests.InvitationList) (tests.InvitationPage, error)
	GetInvitation(ctx context.Context, id tests.InvitationID) (tests.Invitation, error)
}

// Questions is what M7 reads from M3 (*library.Service): the question text
// and options (CandidateView), the correct option and test cases
// (GradingView) and language names. Company-scoped.
type Questions interface {
	library.QuestionReader
	library.LanguageReader
}

// Submissions is what M7 reads from M6 (*grading.Service).
type Submissions interface {
	Latest(ctx context.Context, answerID grading.AnswerID, kind grading.Kind) (grading.Submission, error)
}

// Timeline is M8's read contract for M7 (Modules tab, Shared contracts).
// Both methods are company-scoped. Until M8 is merged the server wires
// NoTimeline; M8's service implements this interface (or the server adapts
// it).
type Timeline interface {
	// ForAttempt returns an attempt's integrity events, oldest first.
	ForAttempt(ctx context.Context, attemptID runner.AttemptID) ([]IntegrityEvent, error)
	// FlagCounts returns the number of flagged events per attempt; an
	// attempt with none may be missing from the map.
	FlagCounts(ctx context.Context, attemptIDs []runner.AttemptID) (map[runner.AttemptID]int, error)
}

// IntegrityEvent is one signal M8 recorded during an attempt (FR-17).
type IntegrityEvent struct {
	// Type is tab_hidden, window_blur or paste.
	Type       string              `json:"type"`
	OccurredAt time.Time           `json:"occurred_at"`
	QuestionID *library.QuestionID `json:"question_id"`
	// PasteLength is the number of characters pasted (paste only).
	PasteLength *int `json:"paste_length"`
}

// NoTimeline is a Timeline with no events, used until M8 is merged.
type NoTimeline struct{}

// ForAttempt implements Timeline.
func (NoTimeline) ForAttempt(context.Context, runner.AttemptID) ([]IntegrityEvent, error) {
	return []IntegrityEvent{}, nil
}

// FlagCounts implements Timeline.
func (NoTimeline) FlagCounts(context.Context, []runner.AttemptID) (map[runner.AttemptID]int, error) {
	return map[runner.AttemptID]int{}, nil
}

// ---------- results list ----------

// SortKey orders the results list.
type SortKey string

const (
	SortScore    SortKey = "score"
	SortName     SortKey = "name"
	SortStarted  SortKey = "started_at"
	SortFinished SortKey = "finished_at"
	SortRating   SortKey = "rating"
	SortFlags    SortKey = "flags"
)

// Valid reports whether k is a known sort key.
func (k SortKey) Valid() bool {
	switch k {
	case SortScore, SortName, SortStarted, SortFinished, SortRating, SortFlags:
		return true
	}
	return false
}

// ResultsQuery sorts and filters GET /tests/:id/results and the CSV export.
type ResultsQuery struct {
	Sort SortKey // default score
	Desc bool    // default: descending for score, rating and flags
	// Status keeps in_progress or finished attempts; empty keeps both.
	Status runner.AttemptStatus
	// Passed keeps passed (true) or failed (false) attempts; nil keeps all,
	// including those not finished yet.
	Passed *bool
	// Search keeps candidates whose name or email contains it (any case).
	Search string
}

// ModuleStatus is where a candidate is with one module.
type ModuleStatus string

const (
	ModuleNotStarted ModuleStatus = "not_started"
	ModuleInProgress ModuleStatus = "in_progress"
	ModuleSubmitted  ModuleStatus = "submitted"
)

// Candidate is who took the attempt.
type Candidate struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// ResultsTest is the test a results list belongs to.
type ResultsTest struct {
	ID      tests.TestID   `json:"id"`
	Name    string         `json:"name"`
	Modules []ResultModule `json:"modules"` // test order
}

// ResultModule is a column of the results list: one module of the test.
type ResultModule struct {
	ID           tests.TestModuleID `json:"id"`
	Position     int                `json:"position"`
	Name         string             `json:"name"`
	Type         library.ModuleType `json:"type"`
	PassingGrade float64            `json:"passing_grade"`
}

// ResultsList is GET /tests/:id/results.
type ResultsList struct {
	Test  ResultsTest `json:"test"`
	Items []ResultRow `json:"items"`
	// Invited counts every invitation, started or not.
	Invited int `json:"invited"`
}

// ResultRow is one attempt on the results list.
type ResultRow struct {
	AttemptID     runner.AttemptID     `json:"attempt_id"`
	InvitationID  tests.InvitationID   `json:"invitation_id"`
	Candidate     Candidate            `json:"candidate"`
	Status        runner.AttemptStatus `json:"status"`
	StartedAt     time.Time            `json:"started_at"`
	FinishedAt    *time.Time           `json:"finished_at"`
	FinishReason  *runner.FinishReason `json:"finish_reason"`
	TotalEarned   *float64             `json:"total_earned"`
	TotalPossible *float64             `json:"total_possible"`
	TotalScore    *float64             `json:"total_score"` // percent; nil until finished
	Passed        *bool                `json:"passed"`
	Modules       []ModuleScore        `json:"modules"` // the test's modules, in test order
	FlagCount     int                  `json:"flag_count"`
	Rating        *int                 `json:"rating"`
	Notes         string               `json:"-"` // CSV only
}

// ModuleScore is one module's cell in a results row.
type ModuleScore struct {
	TestModuleID tests.TestModuleID `json:"test_module_id"`
	Status       ModuleStatus       `json:"status"`
	Score        *float64           `json:"score"` // percent; nil until submitted and graded
	Passed       *bool              `json:"passed"`
}

// ---------- attempt detail ----------

// AttemptDetail is GET /attempts/:id: the whole attempt for review.
type AttemptDetail struct {
	ID            runner.AttemptID     `json:"id"`
	Test          AttemptTest          `json:"test"`
	InvitationID  tests.InvitationID   `json:"invitation_id"`
	Candidate     Candidate            `json:"candidate"`
	Status        runner.AttemptStatus `json:"status"`
	StartedAt     time.Time            `json:"started_at"`
	FinishedAt    *time.Time           `json:"finished_at"`
	FinishReason  *runner.FinishReason `json:"finish_reason"`
	TotalEarned   *float64             `json:"total_earned"`
	TotalPossible *float64             `json:"total_possible"`
	TotalScore    *float64             `json:"total_score"`
	Passed        *bool                `json:"passed"`
	Modules       []ModuleDetail       `json:"modules"` // test order
	Integrity     Integrity            `json:"integrity"`
	Review        Review               `json:"review"`
}

// AttemptTest names the attempt's test.
type AttemptTest struct {
	ID   tests.TestID `json:"id"`
	Name string       `json:"name"`
}

// ModuleDetail is one module of the attempt with its questions.
type ModuleDetail struct {
	TestModuleID tests.TestModuleID   `json:"test_module_id"`
	Position     int                  `json:"position"`
	Name         string               `json:"name"`
	Type         library.ModuleType   `json:"type"`
	PassingGrade float64              `json:"passing_grade"`
	TimeLimitSec int                  `json:"time_limit_sec"`
	Status       ModuleStatus         `json:"status"`
	StartedAt    *time.Time           `json:"started_at"`
	DeadlineAt   *time.Time           `json:"deadline_at"`
	SubmittedAt  *time.Time           `json:"submitted_at"`
	SubmitReason *runner.SubmitReason `json:"submit_reason"`
	Earned       *float64             `json:"earned"`
	MaxScore     *float64             `json:"max_score"`
	Score        *float64             `json:"score"`
	Passed       *bool                `json:"passed"`
	TimeSpentSec int                  `json:"time_spent_sec"` // sum over its answers
	Questions    []QuestionDetail     `json:"questions"`      // the order the candidate saw
}

// QuestionDetail is one question with the candidate's answer.
type QuestionDetail struct {
	ID       library.QuestionID `json:"id"`
	Number   int                `json:"number"` // 1-based, in the candidate's order
	Type     library.ModuleType `json:"type"`
	Body     string             `json:"body"`
	ImageURL *string            `json:"image_url"`
	MaxScore float64            `json:"max_score"`
	// Score is nil when not answered yet, or while its code is grading.
	Score        *float64   `json:"score"`
	Answered     bool       `json:"answered"`
	TimeSpentSec int        `json:"time_spent_sec"`
	AnsweredAt   *time.Time `json:"answered_at"`
	// Multiple choice: every option with the correct and chosen one marked.
	Options []OptionDetail `json:"options"`
	// Programming: the saved code and its last submit.
	Code *CodeAnswer `json:"code"`
}

// OptionDetail is a multiple-choice option for review.
type OptionDetail struct {
	ID       library.OptionID `json:"id"`
	Label    string           `json:"label"`
	Body     string           `json:"body"`
	Correct  bool             `json:"correct"`
	Selected bool             `json:"selected"`
}

// CodeAnswer is a programming answer: the code in the editor when last
// saved, and the last Submit (the one that counts).
type CodeAnswer struct {
	LanguageID *library.LanguageID `json:"language_id"`
	Language   *string             `json:"language"` // display name
	Source     string              `json:"source"`
	// Submission is nil when the candidate never pressed Submit.
	Submission *SubmissionDetail `json:"submission"`
}

// SubmissionDetail is the last Submit with every case, hidden ones
// included: recruiters see their input, expected output and output.
type SubmissionDetail struct {
	ID         grading.SubmissionID `json:"id"`
	Status     grading.Status       `json:"status"`
	LanguageID library.LanguageID   `json:"language_id"`
	Source     string               `json:"source"`
	Score      *float64             `json:"score"`
	MaxScore   *float64             `json:"max_score"`
	Error      *string              `json:"error"`
	Revision   int                  `json:"revision"`
	GradedAt   *time.Time           `json:"graded_at"`
	CreatedAt  time.Time            `json:"created_at"`
	Cases      []CaseDetail         `json:"cases"`
}

// CaseDetail is one case's result. Stdin and ExpectedOutput come from M3
// and are nil when the case has since been replaced.
type CaseDetail struct {
	grading.CaseResult
	Stdin          *string `json:"stdin"`
	ExpectedOutput *string `json:"expected_output"`
}

// Integrity is the attempt's integrity events.
type Integrity struct {
	FlagCount int              `json:"flag_count"`
	Events    []IntegrityEvent `json:"events"`
}

// ---------- review ----------

// Review is a recruiter's rating and notes on an attempt (FR-22). A zero
// Review (no rating, empty notes, never saved) has UpdatedAt nil.
type Review struct {
	Rating     *int             `json:"rating"`
	Notes      string           `json:"notes"`
	ReviewedBy *identity.UserID `json:"reviewed_by"`
	UpdatedAt  *time.Time       `json:"updated_at"`
}

// SaveReview is the body of PUT /attempts/:id/review. It replaces both
// fields: a nil rating clears it.
type SaveReview struct {
	Rating *int   `json:"rating"`
	Notes  string `json:"notes"`
}
