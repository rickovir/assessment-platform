package integrity

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/assessment-platform/api/db/sqlc"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/runner"
)

// Repository is M8's data access to integrity_events. Every method takes the
// company from identity.CompanyFromContext.
type Repository struct {
	q *sqlc.Queries
}

// NewRepository returns the Postgres repository.
func NewRepository(db *platform.DB) *Repository {
	return &Repository{q: sqlc.New(db)}
}

func company(ctx context.Context) (uuid.UUID, error) {
	cid, err := identity.CompanyFromContext(ctx)
	return cid.UUID(), err
}

// Count returns the number of events stored for an attempt.
func (r *Repository) Count(ctx context.Context, id runner.AttemptID) (int, error) {
	cid, err := company(ctx)
	if err != nil {
		return 0, err
	}
	n, err := r.q.CountEvents(ctx, sqlc.CountEventsParams{CompanyID: cid, AttemptID: id.UUID()})
	return int(n), err
}

// Insert stores events (already validated) and returns how many were new.
// An event whose client ID is already stored for the attempt is skipped.
func (r *Repository) Insert(ctx context.Context, id runner.AttemptID, events []NewEvent) (int, error) {
	cid, err := company(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range events {
		p := sqlc.InsertEventParams{
			CompanyID: cid, AttemptID: id.UUID(), ClientEventID: e.ClientID,
			Type: string(e.Type), OccurredAt: e.OccurredAt,
		}
		if e.QuestionID != nil {
			p.QuestionID = uuid.NullUUID{UUID: *e.QuestionID, Valid: true}
		}
		if e.PasteLength != nil {
			p.PasteLength = pgtype.Int4{Int32: int32(*e.PasteLength), Valid: true} //nolint:gosec // bounded by MaxPasteLength
		}
		rows, err := r.q.InsertEvent(ctx, p)
		if err != nil {
			return n, err
		}
		n += int(rows)
	}
	return n, nil
}

// List returns an attempt's events, oldest first.
func (r *Repository) List(ctx context.Context, id runner.AttemptID) ([]Event, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.ListEvents(ctx, sqlc.ListEventsParams{CompanyID: cid, AttemptID: id.UUID()})
	if err != nil {
		return nil, err
	}
	out := make([]Event, len(rows))
	for i, row := range rows {
		e := Event{ID: row.ID, Type: EventType(row.Type), OccurredAt: row.OccurredAt}
		if row.QuestionID.Valid {
			q := library.QuestionID(row.QuestionID.UUID)
			e.QuestionID = &q
		}
		if row.PasteLength.Valid {
			n := int(row.PasteLength.Int32)
			e.PasteLength = &n
		}
		out[i] = e
	}
	return out, nil
}

// CountByAttempt returns the event count of each given attempt that has any.
func (r *Repository) CountByAttempt(ctx context.Context, ids []runner.AttemptID) (map[runner.AttemptID]int, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	raw := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		raw[i] = id.UUID()
	}
	rows, err := r.q.CountEventsByAttempt(ctx, sqlc.CountEventsByAttemptParams{CompanyID: cid, AttemptIds: raw})
	if err != nil {
		return nil, err
	}
	out := make(map[runner.AttemptID]int, len(rows))
	for _, row := range rows {
		out[runner.AttemptID(row.AttemptID)] = int(row.Flags)
	}
	return out, nil
}
