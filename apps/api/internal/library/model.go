// Package library is M3 Content Library: recruiters build reusable modules of
// multiple-choice and programming questions. Other modules read questions
// only through QuestionReader and LanguageReader, and M4 locks a module with
// LockModule when it publishes a test.
package library

import (
	"time"

	"github.com/google/uuid"
)

// ModuleID identifies a module.
type ModuleID uuid.UUID

// UUID returns the ID as a uuid.UUID, for sqlc parameters.
func (id ModuleID) UUID() uuid.UUID { return uuid.UUID(id) }

func (id ModuleID) String() string { return uuid.UUID(id).String() }

// MarshalText renders the ID as a UUID string in JSON.
func (id ModuleID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// QuestionID identifies a question.
type QuestionID uuid.UUID

// UUID returns the ID as a uuid.UUID, for sqlc parameters.
func (id QuestionID) UUID() uuid.UUID { return uuid.UUID(id) }

func (id QuestionID) String() string { return uuid.UUID(id).String() }

// MarshalText renders the ID as a UUID string in JSON.
func (id QuestionID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// OptionID identifies a multiple-choice option (the candidate's answer).
type OptionID = uuid.UUID

// TestCaseID identifies a programming test case.
type TestCaseID = uuid.UUID

// LanguageID is languages.id, the platform's own ID for a language. The
// Judge0 ID is Language.Judge0ID.
type LanguageID int32

// ModuleType is the kind of questions a module holds.
type ModuleType string

const (
	ModuleMCQ         ModuleType = "mcq"
	ModuleProgramming ModuleType = "programming"
)

// Valid reports whether t is a known module type.
func (t ModuleType) Valid() bool { return t == ModuleMCQ || t == ModuleProgramming }

// Complexity is a module's difficulty label (FR-04).
type Complexity string

const (
	ComplexityEasy    Complexity = "easy"
	ComplexityMedium  Complexity = "medium"
	ComplexityComplex Complexity = "complex"
)

// Valid reports whether c is a known complexity.
func (c Complexity) Valid() bool {
	return c == ComplexityEasy || c == ComplexityMedium || c == ComplexityComplex
}

// CompareMode is how a programming question compares output: trimmed
// (trailing whitespace ignored, the default) or exact.
type CompareMode string

const (
	CompareTrimmed CompareMode = "trimmed"
	CompareExact   CompareMode = "exact"
)

// VerifyStatus is the state of a programming question's reference check (FR-05).
type VerifyStatus string

const (
	VerifyUnverified VerifyStatus = "unverified" // never run, or changed since
	VerifyPending    VerifyStatus = "pending"    // a verify job is queued or running
	VerifyPassed     VerifyStatus = "passed"     // the reference solution passed every case
	VerifyFailed     VerifyStatus = "failed"     // at least one case did not pass
	VerifyError      VerifyStatus = "error"      // the sandbox could not run it; try again
)

// Points are a multiple-choice module's default points per answer (spec: 1 / 0 / 0).
type Points struct {
	Correct float64 `json:"correct"`
	Wrong   float64 `json:"wrong"`
	Blank   float64 `json:"blank"`
}

// ModuleSettings are stored in modules.settings.
type ModuleSettings struct {
	ShuffleQuestions bool   `json:"shuffle_questions"`
	ShuffleOptions   bool   `json:"shuffle_options"` // multiple choice only
	Points           Points `json:"points"`          // multiple choice only
}

// DefaultSettings are a new module's settings.
func DefaultSettings() ModuleSettings {
	return ModuleSettings{Points: Points{Correct: 1}}
}

// Module is a reusable set of questions of one type.
type Module struct {
	ID            ModuleID       `json:"id"`
	Type          ModuleType     `json:"type"`
	Name          string         `json:"name"`
	Complexity    Complexity     `json:"complexity"`
	TotalTimeSec  int            `json:"total_time_sec"`
	Tags          []string       `json:"tags"`
	Intro         string         `json:"intro"`
	Settings      ModuleSettings `json:"settings"`
	CopiedFrom    *ModuleID      `json:"copied_from"`
	LockedAt      *time.Time     `json:"locked_at"`
	ArchivedAt    *time.Time     `json:"archived_at"`
	QuestionCount int            `json:"question_count"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// Locked reports whether a published test uses the module.
func (m Module) Locked() bool { return m.LockedAt != nil }

// Option is one choice of a multiple-choice question, with its answer.
type Option struct {
	ID        OptionID `json:"id"`
	Label     string   `json:"label"`
	Body      string   `json:"body"`
	IsCorrect bool     `json:"is_correct"`
}

// TestCase is one stdin/stdout case of a programming question.
type TestCase struct {
	ID             TestCaseID `json:"id"`
	Position       int        `json:"position"`
	Stdin          string     `json:"stdin"`
	ExpectedOutput string     `json:"expected_output"`
	Weight         float64    `json:"weight"`
	IsSample       bool       `json:"is_sample"`
}

// VerifyCase is the reference solution's result on one test case.
type VerifyCase struct {
	Position      int    `json:"position"`
	IsSample      bool   `json:"is_sample"`
	Status        string `json:"status"`
	TimeMs        int64  `json:"time_ms"`
	MemoryKB      int    `json:"memory_kb"`
	Stdout        string `json:"stdout"`
	Stderr        string `json:"stderr"`
	CompileOutput string `json:"compile_output"`
	Message       string `json:"message"`
}

// Verification is the last Verify of a programming question.
type Verification struct {
	Status     VerifyStatus `json:"status"`
	VerifiedAt *time.Time   `json:"verified_at"`
	Message    string       `json:"message,omitempty"`
	Cases      []VerifyCase `json:"cases"`
}

// verifyResult is what questions.verify_result stores.
type verifyResult struct {
	Message string       `json:"message,omitempty"`
	Cases   []VerifyCase `json:"cases"`
}

// Question is the recruiter's full view of a question, answers included.
type Question struct {
	ID          QuestionID `json:"id"`
	ModuleID    ModuleID   `json:"module_id"`
	Type        ModuleType `json:"type"`
	Position    int        `json:"position"`
	Body        string     `json:"body"`
	ImageURL    *string    `json:"image_url"`
	MaxScore    float64    `json:"max_score"`
	Explanation string     `json:"explanation"`
	// Multiple choice
	Options []Option `json:"options"`
	// Programming
	StarterCode         map[string]string `json:"starter_code"`
	ReferenceSource     string            `json:"reference_source"`
	ReferenceLanguageID *LanguageID       `json:"reference_language_id"`
	CompareMode         CompareMode       `json:"compare_mode"`
	CPUTimeMs           *int              `json:"cpu_time_ms"`
	MemoryKB            *int              `json:"memory_kb"`
	TestCases           []TestCase        `json:"test_cases"`
	Verification        Verification      `json:"verification"`
	Revision            int               `json:"-"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

// questionConfig is what questions.config stores.
type questionConfig struct {
	StarterCode map[string]string `json:"starter_code,omitempty"`
}

// Language is a programming language on offer.
type Language struct {
	ID          LanguageID `json:"id"`
	Slug        string     `json:"slug"`
	DisplayName string     `json:"display_name"`
	Judge0ID    int        `json:"judge0_id"`
	MonacoMode  string     `json:"monaco_mode"`
	Enabled     bool       `json:"-"`
}

// ---------- requests ----------

// ModuleList filters GET /modules.
type ModuleList struct {
	Type            ModuleType
	Tag             string
	Query           string
	IncludeArchived bool
	Cursor          *ModuleID
	Limit           int
}

// ModulePage is one page of modules; NextCursor is nil on the last page.
type ModulePage struct {
	Items      []Module  `json:"items"`
	NextCursor *ModuleID `json:"next_cursor"`
}

// CreateModule is the body of POST /modules.
type CreateModule struct {
	Type         ModuleType      `json:"type"`
	Name         string          `json:"name"`
	Complexity   Complexity      `json:"complexity"`
	TotalTimeSec int             `json:"total_time_sec"`
	Tags         []string        `json:"tags"`
	Intro        string          `json:"intro"`
	Settings     *ModuleSettings `json:"settings"`
}

// UpdateModule is the body of PATCH /modules/:id. Absent fields stay as they are.
type UpdateModule struct {
	Name         *string         `json:"name"`
	Complexity   *Complexity     `json:"complexity"`
	TotalTimeSec *int            `json:"total_time_sec"`
	Tags         *[]string       `json:"tags"`
	Intro        *string         `json:"intro"`
	Settings     *ModuleSettings `json:"settings"`
}

// OptionInput is one option in a question body. Options are labelled A to E
// in the order given.
type OptionInput struct {
	Body      string `json:"body"`
	IsCorrect bool   `json:"is_correct"`
}

// QuestionInput is the body of POST /modules/:id/questions and, with absent
// fields left as they are, PATCH /questions/:id. For the nullable settings
// an empty image_url, a zero cpu_time_ms or memory_kb, and a zero
// reference_language_id clear the value (limits fall back to the defaults).
type QuestionInput struct {
	Body        *string        `json:"body"`
	ImageURL    *string        `json:"image_url"`
	MaxScore    *float64       `json:"max_score"`
	Explanation *string        `json:"explanation"`
	Options     *[]OptionInput `json:"options"`

	StarterCode         *map[string]string `json:"starter_code"`
	ReferenceSource     *string            `json:"reference_source"`
	ReferenceLanguageID *LanguageID        `json:"reference_language_id"`
	CompareMode         *CompareMode       `json:"compare_mode"`
	CPUTimeMs           *int               `json:"cpu_time_ms"`
	MemoryKB            *int               `json:"memory_kb"`
}

// TestCaseInput is one case in PUT /questions/:id/test-cases.
type TestCaseInput struct {
	Stdin          string  `json:"stdin"`
	ExpectedOutput string  `json:"expected_output"`
	Weight         float64 `json:"weight"`
	IsSample       bool    `json:"is_sample"`
}

// ReplaceTestCases is the body of PUT /questions/:id/test-cases.
type ReplaceTestCases struct {
	Cases []TestCaseInput `json:"cases"`
}

// ---------- views for other modules (QuestionReader) ----------

// CandidateOption is an option without its answer.
type CandidateOption struct {
	ID    OptionID `json:"id"`
	Label string   `json:"label"`
	Body  string   `json:"body"`
}

// SampleCase is a sample test case the candidate may see.
type SampleCase struct {
	Stdin          string `json:"stdin"`
	ExpectedOutput string `json:"expected_output"`
}

// CandidateQuestion is what a candidate may see of a question: never the
// correct option, the explanation, the reference solution or a hidden case.
type CandidateQuestion struct {
	ID       QuestionID `json:"id"`
	Type     ModuleType `json:"type"`
	Position int        `json:"position"`
	Body     string     `json:"body"`
	ImageURL *string    `json:"image_url"`
	MaxScore float64    `json:"max_score"`
	// Multiple choice
	Options []CandidateOption `json:"options,omitempty"`
	// Programming
	StarterCode     map[string]string `json:"starter_code,omitempty"`
	Samples         []SampleCase      `json:"samples,omitempty"`
	HiddenCaseCount int               `json:"hidden_case_count,omitempty"`
	CPUTimeMs       int               `json:"cpu_time_ms,omitempty"`
	MemoryKB        int               `json:"memory_kb,omitempty"`
}

// GradingCase is a test case as M6 grades it.
type GradingCase struct {
	ID             TestCaseID
	Position       int
	Stdin          string
	ExpectedOutput string
	Weight         float64
	IsSample       bool
}

// GradingQuestion is everything M6 needs to grade an answer.
type GradingQuestion struct {
	ID       QuestionID
	ModuleID ModuleID
	Type     ModuleType
	MaxScore float64
	// Multiple choice: the correct option and the module's points.
	CorrectOptionID OptionID
	Points          Points
	// Programming: every case in position order, and the run settings.
	Cases       []GradingCase
	CPUTimeMs   int // 0 = M2's default
	MemoryKB    int // 0 = M2's default
	CompareMode CompareMode
}
