-- M8 Integrity queries. Every query filters on company_id.

-- name: InsertEvent :execrows
INSERT INTO integrity_events (company_id, attempt_id, client_event_id, type, occurred_at, question_id, paste_length)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (attempt_id, client_event_id) DO NOTHING;

-- name: CountEvents :one
SELECT count(*) FROM integrity_events WHERE company_id = $1 AND attempt_id = $2;

-- name: ListEvents :many
SELECT * FROM integrity_events
WHERE company_id = $1 AND attempt_id = $2
ORDER BY occurred_at, received_at, id;

-- name: CountEventsByAttempt :many
SELECT attempt_id, count(*)::int AS flags FROM integrity_events
WHERE company_id = $1 AND attempt_id = ANY(sqlc.arg(attempt_ids)::uuid[])
GROUP BY attempt_id;
