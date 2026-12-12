package integrity

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/runner"
)

// store is the data access the service needs (*Repository).
type store interface {
	Count(ctx context.Context, id runner.AttemptID) (int, error)
	Insert(ctx context.Context, id runner.AttemptID, events []NewEvent) (int, error)
	List(ctx context.Context, id runner.AttemptID) ([]Event, error)
	CountByAttempt(ctx context.Context, ids []runner.AttemptID) (map[runner.AttemptID]int, error)
}

// Service is M8's logic. Every method is scoped to
// identity.CompanyFromContext: another company's attempt is not_found.
type Service struct {
	repo     store
	attempts Attempts
	now      func() time.Time
}

// Option configures the service.
type Option func(*Service)

// WithClock replaces time.Now (tests).
func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

// NewService builds the service.
func NewService(repo store, attempts Attempts, opts ...Option) *Service {
	s := &Service{repo: repo, attempts: attempts, now: time.Now}
	for _, o := range opts {
		o(s)
	}
	return s
}

var _ Timeline = (*Service)(nil)

// Record stores a batch of events from the candidate's browser (FR-17).
//
// Each event is checked; one bad event refuses the batch with
// validation_failed, keyed events.N.field. The browser's clock is not
// trusted: occurred_at is clamped to the attempt's start and its end (or
// now). A question the attempt never showed is dropped from the event, not
// refused. Events already stored (same client ID) and events past
// MaxPerAttempt are skipped. A batch for an attempt that finished more
// than FinishGrace ago is a conflict.
func (s *Service) Record(ctx context.Context, id runner.AttemptID, in RecordBatch) (Recorded, error) {
	if err := validate(in); err != nil {
		return Recorded{}, err
	}
	a, err := s.attempts.Attempt(ctx, id)
	if err != nil {
		return Recorded{}, err
	}
	now := s.now()
	end := now
	if a.FinishedAt != nil {
		if now.Sub(*a.FinishedAt) > FinishGrace {
			return Recorded{}, apperr.New(apperr.CodeConflict, "this test is finished")
		}
		end = *a.FinishedAt
	}
	shown := map[uuid.UUID]bool{}
	for _, m := range a.Modules {
		for _, q := range m.QuestionOrder {
			shown[q.UUID()] = true
		}
	}

	stored, err := s.repo.Count(ctx, id)
	if err != nil {
		return Recorded{}, err
	}
	room := MaxPerAttempt - stored
	if room <= 0 {
		return Recorded{}, nil
	}
	events := make([]NewEvent, 0, min(room, len(in.Events)))
	for _, e := range in.Events {
		if len(events) == room {
			break
		}
		e.OccurredAt = clamp(e.OccurredAt, a.StartedAt, end).UTC()
		if e.QuestionID != nil && !shown[*e.QuestionID] {
			e.QuestionID = nil
		}
		events = append(events, e)
	}
	n, err := s.repo.Insert(ctx, id, events)
	if err != nil {
		return Recorded{}, err
	}
	return Recorded{Recorded: n}, nil
}

func validate(in RecordBatch) error {
	if len(in.Events) == 0 {
		return apperr.Validation(map[string]string{"events": "must have at least one event"})
	}
	if len(in.Events) > MaxBatch {
		return apperr.Validation(map[string]string{"events": fmt.Sprintf("must have at most %d events", MaxBatch)})
	}
	fields := map[string]string{}
	for i, e := range in.Events {
		key := func(f string) string { return fmt.Sprintf("events.%d.%s", i, f) }
		if e.ClientID == uuid.Nil {
			fields[key("client_id")] = "is required"
		}
		if !e.Type.Valid() {
			fields[key("type")] = "must be tab_hidden, window_blur or paste"
		}
		if e.OccurredAt.IsZero() {
			fields[key("occurred_at")] = "is required"
		}
		switch {
		case e.Type == Paste && e.PasteLength == nil:
			fields[key("paste_length")] = "is required for paste"
		case e.Type != Paste && e.PasteLength != nil:
			fields[key("paste_length")] = "is only for paste"
		case e.PasteLength != nil && (*e.PasteLength < 0 || *e.PasteLength > MaxPasteLength):
			fields[key("paste_length")] = fmt.Sprintf("must be between 0 and %d", MaxPasteLength)
		}
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

func clamp(t, lo, hi time.Time) time.Time {
	if t.Before(lo) {
		return lo
	}
	if t.After(hi) {
		return hi
	}
	return t
}

// ForAttempt implements Timeline: the attempt's events, oldest first.
func (s *Service) ForAttempt(ctx context.Context, id runner.AttemptID) ([]Event, error) {
	// Through M5 so another company's attempt is not_found, not empty.
	if _, err := s.attempts.Attempt(ctx, id); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, id)
}

// FlagCounts implements Timeline. Every event is a flag.
func (s *Service) FlagCounts(ctx context.Context, ids []runner.AttemptID) (map[runner.AttemptID]int, error) {
	if len(ids) == 0 {
		if _, err := company(ctx); err != nil {
			return nil, err
		}
		return map[runner.AttemptID]int{}, nil
	}
	return s.repo.CountByAttempt(ctx, ids)
}
