// Package tests is M4 Tests and Invitations: recruiters turn library modules
// into a test with a deadline, publish it (which locks the modules through
// M3's ModuleLocker) and invite candidates by email with a personal link.
// M5 reads tests through TestReader and resolves links through
// InvitationResolver; it records progress through InvitationProgress.
package tests

import (
	"time"

	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
)

// TestID identifies a test.
type TestID uuid.UUID

// UUID returns the ID as a uuid.UUID, for sqlc parameters.
func (id TestID) UUID() uuid.UUID { return uuid.UUID(id) }

func (id TestID) String() string { return uuid.UUID(id).String() }

// MarshalText renders the ID as a UUID string in JSON.
func (id TestID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// TestModuleID identifies one module of a test (test_modules.id). M5 keys
// module attempts on it.
type TestModuleID uuid.UUID

// UUID returns the ID as a uuid.UUID, for sqlc parameters.
func (id TestModuleID) UUID() uuid.UUID { return uuid.UUID(id) }

func (id TestModuleID) String() string { return uuid.UUID(id).String() }

// MarshalText renders the ID as a UUID string in JSON.
func (id TestModuleID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// InvitationID identifies an invitation.
type InvitationID uuid.UUID

// UUID returns the ID as a uuid.UUID, for sqlc parameters.
func (id InvitationID) UUID() uuid.UUID { return uuid.UUID(id) }

func (id InvitationID) String() string { return uuid.UUID(id).String() }

// MarshalText renders the ID as a UUID string in JSON.
func (id InvitationID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// CandidateID identifies a candidate (one per email per company).
type CandidateID = uuid.UUID

// Status is a test's state (FR-07). Closed is never stored: it is an open
// test whose deadline has passed.
type Status string

const (
	StatusDraft  Status = "draft"
	StatusOpen   Status = "open"
	StatusClosed Status = "closed"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool { return s == StatusDraft || s == StatusOpen || s == StatusClosed }

// computeStatus turns the stored status ("draft" or "open") into the one
// recruiters and candidates see at time now.
func computeStatus(stored string, deadline, now time.Time) Status {
	if stored != string(StatusOpen) {
		return StatusDraft
	}
	if !now.Before(deadline) {
		return StatusClosed
	}
	return StatusOpen
}

// InvitationStatus is where a candidate is with their invitation.
type InvitationStatus string

const (
	InvitationPending   InvitationStatus = "pending"   // email queued
	InvitationSent      InvitationStatus = "sent"      // email delivered to the mail server
	InvitationStarted   InvitationStatus = "started"   // the candidate opened the test (M5)
	InvitationCompleted InvitationStatus = "completed" // the candidate finished (M5)
)

// Valid reports whether s is a known invitation status.
func (s InvitationStatus) Valid() bool {
	switch s {
	case InvitationPending, InvitationSent, InvitationStarted, InvitationCompleted:
		return true
	}
	return false
}

// Test is a test as the list shows it.
type Test struct {
	ID              TestID     `json:"id"`
	Name            string     `json:"name"`
	Intro           string     `json:"intro"`
	DeadlineAt      time.Time  `json:"deadline_at"`
	Sequential      bool       `json:"sequential"`
	Status          Status     `json:"status"`
	PublishedAt     *time.Time `json:"published_at"`
	ModuleCount     int        `json:"module_count"`
	InvitationCount int        `json:"invitation_count"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`

	stored string // "draft" or "open"
}

// Published reports whether the test has been published (open or closed).
func (t Test) Published() bool { return t.stored == string(StatusOpen) }

// ModuleSummary is what a test shows of a library module, read through M3.
type ModuleSummary struct {
	Name          string             `json:"name"`
	Type          library.ModuleType `json:"type"`
	QuestionCount int                `json:"question_count"`
	TotalTimeSec  int                `json:"total_time_sec"`
	LockedAt      *time.Time         `json:"locked_at"`
	ArchivedAt    *time.Time         `json:"archived_at"`
}

// TestModule is one module of a test with its settings.
type TestModule struct {
	ID                 TestModuleID         `json:"id"`
	ModuleID           library.ModuleID     `json:"module_id"`
	Position           int                  `json:"position"`
	TimeLimitSec       int                  `json:"time_limit_sec"`
	PassingGrade       float64              `json:"passing_grade"`
	AllowedLanguageIDs []library.LanguageID `json:"allowed_language_ids"`
	Module             ModuleSummary        `json:"module"`
}

// TestDetail is one test with its modules and invitation counts.
type TestDetail struct {
	Test
	Modules     []TestModule             `json:"modules"`
	Invitations map[InvitationStatus]int `json:"invitations"`
}

// Candidate is a person invited by email.
type Candidate struct {
	ID    CandidateID `json:"id"`
	Email string      `json:"email"`
	Name  string      `json:"name"`
}

// Invitation is a candidate's invitation to a test, as recruiters see it.
type Invitation struct {
	ID          InvitationID     `json:"id"`
	TestID      TestID           `json:"test_id"`
	Candidate   Candidate        `json:"candidate"`
	Status      InvitationStatus `json:"status"`
	SentAt      *time.Time       `json:"sent_at"`
	SendCount   int              `json:"send_count"`
	LastError   *string          `json:"last_error"`
	StartedAt   *time.Time       `json:"started_at"`
	CompletedAt *time.Time       `json:"completed_at"`
	// Link is the candidate's personal link; nil when it was issued under
	// another INVITATION_KEY (resend issues a new one).
	Link      *string   `json:"link"`
	CreatedAt time.Time `json:"created_at"`

	tokenHash []byte
	tokenSalt []byte
}

// ---------- requests ----------

// TestList filters GET /tests.
type TestList struct {
	Status Status
	Cursor *TestID
	Limit  int
}

// TestPage is one page of tests; NextCursor is nil on the last page.
type TestPage struct {
	Items      []Test  `json:"items"`
	NextCursor *TestID `json:"next_cursor"`
}

// TestModuleInput is one module in POST /tests or PUT /tests/:id/modules,
// in test order. Zero TimeLimitSec means the module's total time; nil
// PassingGrade means 50; nil AllowedLanguageIDs (programming) means every
// enabled language.
type TestModuleInput struct {
	ModuleID           uuid.UUID             `json:"module_id"`
	TimeLimitSec       int                   `json:"time_limit_sec"`
	PassingGrade       *float64              `json:"passing_grade"`
	AllowedLanguageIDs *[]library.LanguageID `json:"allowed_language_ids"`
}

// CreateTest is the body of POST /tests.
type CreateTest struct {
	Name       string            `json:"name"`
	Intro      string            `json:"intro"`
	DeadlineAt time.Time         `json:"deadline_at"`
	Sequential bool              `json:"sequential"`
	Modules    []TestModuleInput `json:"modules"`
}

// UpdateTest is the body of PATCH /tests/:id. Absent fields stay as they
// are. Once published only name, intro and deadline_at may change.
type UpdateTest struct {
	Name       *string    `json:"name"`
	Intro      *string    `json:"intro"`
	DeadlineAt *time.Time `json:"deadline_at"`
	Sequential *bool      `json:"sequential"`
}

// SetModules is the body of PUT /tests/:id/modules.
type SetModules struct {
	Modules []TestModuleInput `json:"modules"`
}

// InvitationList filters GET /tests/:id/invitations.
type InvitationList struct {
	Status InvitationStatus
	Cursor *InvitationID
	Limit  int
}

// InvitationPage is one page of invitations, newest first.
type InvitationPage struct {
	Items      []Invitation  `json:"items"`
	NextCursor *InvitationID `json:"next_cursor"`
}

// Invite is the body of POST /tests/:id/invitations: pasted emails, or the
// text of a CSV file with an email column and an optional name column.
type Invite struct {
	Emails string `json:"emails"`
	CSV    string `json:"csv"`
}

// Skipped is an address that was not invited, and why.
type Skipped struct {
	Email  string `json:"email"`
	Reason string `json:"reason"`
}

// InviteResult is the response of POST /tests/:id/invitations.
type InviteResult struct {
	Invited []Invitation `json:"invited"`
	Skipped []Skipped    `json:"skipped"`
}

// ---------- views for other modules ----------

// TestConfig is a test as M5's runner needs it (TestReader).
type TestConfig struct {
	ID         TestID
	Name       string
	Intro      string
	DeadlineAt time.Time
	Sequential bool
	Status     Status
	Modules    []ModuleConfig // in order
}

// ModuleConfig is one module of a test for the runner.
type ModuleConfig struct {
	ID                 TestModuleID
	ModuleID           library.ModuleID
	Position           int
	TimeLimitSec       int
	PassingGrade       float64 // percent of the module's max points
	AllowedLanguageIDs []library.LanguageID
}

// ResolvedInvitation is what a link resolves to (InvitationResolver). M5
// scopes the candidate's requests with identity.WithCompany(CompanyID).
type ResolvedInvitation struct {
	ID             InvitationID
	CompanyID      identity.CompanyID
	TestID         TestID
	CandidateID    CandidateID
	CandidateEmail string
	CandidateName  string
	Status         InvitationStatus
	TestName       string
	DeadlineAt     time.Time
}
