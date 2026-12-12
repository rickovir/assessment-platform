package results

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/assessment-platform/api/db/sqlc"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/runner"
)

// Repository is M7's data access to attempt_reviews. Every method takes the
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

// SaveReview creates or replaces an attempt's review.
func (r *Repository) SaveReview(ctx context.Context, id runner.AttemptID, in SaveReview, by *identity.UserID) (Review, error) {
	cid, err := company(ctx)
	if err != nil {
		return Review{}, err
	}
	p := sqlc.UpsertReviewParams{CompanyID: cid, AttemptID: id.UUID(), Notes: in.Notes}
	if in.Rating != nil {
		p.Rating = pgtype.Int2{Int16: int16(*in.Rating), Valid: true} //nolint:gosec // validated 1 to 5
	}
	if by != nil {
		p.ReviewedBy = uuid.NullUUID{UUID: by.UUID(), Valid: true}
	}
	row, err := r.q.UpsertReview(ctx, p)
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, apperr.Wrap(err, apperr.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return Review{}, err
	}
	return toReview(row), nil
}

// GetReview returns an attempt's review, or a zero Review when none was saved.
func (r *Repository) GetReview(ctx context.Context, id runner.AttemptID) (Review, error) {
	cid, err := company(ctx)
	if err != nil {
		return Review{}, err
	}
	row, err := r.q.GetReview(ctx, sqlc.GetReviewParams{CompanyID: cid, AttemptID: id.UUID()})
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, nil
	}
	if err != nil {
		return Review{}, err
	}
	return toReview(row), nil
}

// ListReviews returns the saved reviews of the given attempts.
func (r *Repository) ListReviews(ctx context.Context, ids []runner.AttemptID) (map[runner.AttemptID]Review, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	raw := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		raw[i] = id.UUID()
	}
	rows, err := r.q.ListReviews(ctx, sqlc.ListReviewsParams{CompanyID: cid, AttemptIds: raw})
	if err != nil {
		return nil, err
	}
	out := make(map[runner.AttemptID]Review, len(rows))
	for _, row := range rows {
		out[runner.AttemptID(row.AttemptID)] = toReview(row)
	}
	return out, nil
}

func toReview(row sqlc.AttemptReview) Review {
	updated := row.UpdatedAt
	rv := Review{Notes: row.Notes, UpdatedAt: &updated}
	if row.Rating.Valid {
		n := int(row.Rating.Int16)
		rv.Rating = &n
	}
	if row.ReviewedBy.Valid {
		u := identity.UserID(row.ReviewedBy.UUID)
		rv.ReviewedBy = &u
	}
	return rv
}
