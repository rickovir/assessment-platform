// Package integrity is M8 Integrity: signals that a candidate may have had
// outside help, recorded in the browser during an attempt (FR-17) and shown
// to recruiters next to the answers (FR-18). It never fails anyone on its own.
//
// The runner (M5) captures three kinds of event, tab_hidden, window_blur and
// paste, and sends them in batches to POST /c/integrity-events behind M5's
// candidate cookie. M8 owns one table, integrity_events, and provides
// Timeline to M7: an attempt's events in order and a flag count per attempt.
package integrity

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/runner"
)

// Limits on what a candidate's browser may send.
const (
	// MaxBatch is the most events one POST /c/integrity-events may carry.
	MaxBatch = 100
	// MaxPerAttempt caps the events stored for one attempt. Past it, new
	// events are accepted and dropped, so a noisy or hostile browser cannot
	// fill the table; the flag count is already high enough to review.
	MaxPerAttempt = 2000
	// FinishGrace is how long after an attempt finishes a batch is still
	// taken: the runner flushes its last events as the candidate leaves.
	FinishGrace = 2 * time.Minute
	// MaxPasteLength bounds paste_length (characters).
	MaxPasteLength = 10_000_000
)

// EventType is what happened in the candidate's browser.
type EventType string

const (
	// TabHidden: the runner page was hidden (another tab, minimised window).
	TabHidden EventType = "tab_hidden"
	// WindowBlur: the window lost focus while the page stayed visible (for
	// example another app over a split screen).
	WindowBlur EventType = "window_blur"
	// Paste: text was pasted into the runner. Only its length is recorded.
	Paste EventType = "paste"
)

// Valid reports whether t is a known event type.
func (t EventType) Valid() bool {
	switch t {
	case TabHidden, WindowBlur, Paste:
		return true
	}
	return false
}

// Event is one recorded signal, as Timeline returns it.
type Event struct {
	ID         uuid.UUID           `json:"id"`
	Type       EventType           `json:"type"`
	OccurredAt time.Time           `json:"occurred_at"`
	QuestionID *library.QuestionID `json:"question_id"`
	// PasteLength is the number of characters pasted (paste only).
	PasteLength *int `json:"paste_length"`
}

// NewEvent is one event in the body of POST /c/integrity-events.
type NewEvent struct {
	// ClientID is minted by the browser; a retried batch reuses it, so the
	// event is stored once.
	ClientID   uuid.UUID  `json:"client_id"`
	Type       EventType  `json:"type"`
	OccurredAt time.Time  `json:"occurred_at"`
	QuestionID *uuid.UUID `json:"question_id"`
	// PasteLength is required for paste and must be absent otherwise.
	PasteLength *int `json:"paste_length"`
}

// RecordBatch is the body of POST /c/integrity-events.
type RecordBatch struct {
	Events []NewEvent `json:"events"`
}

// Recorded is the response of POST /c/integrity-events.
type Recorded struct {
	// Recorded counts the events stored now; duplicates of events already
	// stored, and events past MaxPerAttempt, are not counted.
	Recorded int `json:"recorded"`
}

// Timeline is M8's read contract for M7 (Modules tab, Shared contracts).
// *Service implements it; both methods are company-scoped.
type Timeline interface {
	// ForAttempt returns an attempt's events, oldest first. Another
	// company's attempt is not_found.
	ForAttempt(ctx context.Context, attemptID runner.AttemptID) ([]Event, error)
	// FlagCounts returns the number of flagged events per attempt. Every
	// recorded event is a flag; an attempt with none is missing from the map.
	FlagCounts(ctx context.Context, attemptIDs []runner.AttemptID) (map[runner.AttemptID]int, error)
}

// Attempts is what M8 reads from M5 (runner.AttemptReader): the attempt's
// status and times, and the questions it showed. Company-scoped.
type Attempts interface {
	Attempt(ctx context.Context, id runner.AttemptID) (runner.AttemptRecord, error)
}
