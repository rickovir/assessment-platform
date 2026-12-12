-- M7 Results and Review queries. Every query filters on company_id.

-- name: UpsertReview :one
INSERT INTO attempt_reviews (company_id, attempt_id, rating, notes, reviewed_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (attempt_id) DO UPDATE
  SET rating = EXCLUDED.rating, notes = EXCLUDED.notes, reviewed_by = EXCLUDED.reviewed_by
  WHERE attempt_reviews.company_id = EXCLUDED.company_id
RETURNING *;

-- name: GetReview :one
SELECT * FROM attempt_reviews WHERE company_id = $1 AND attempt_id = $2;

-- name: ListReviews :many
SELECT * FROM attempt_reviews WHERE company_id = $1 AND attempt_id = ANY(sqlc.arg(attempt_ids)::uuid[]);
