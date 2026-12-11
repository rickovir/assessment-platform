-- M4 Tests and Invitations queries. Every query filters on company_id,
-- except GetInvitationByTokenHash: a candidate has no company until their
-- token names one.

-- ---------- tests ----------

-- name: CreateTest :one
INSERT INTO tests (company_id, name, intro, deadline_at, sequential, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetTest :one
SELECT * FROM tests WHERE company_id = $1 AND id = $2;

-- name: GetTestForUpdate :one
-- Locks the test row, so publishing and module changes cannot interleave.
SELECT * FROM tests WHERE company_id = $1 AND id = $2 FOR UPDATE;

-- name: ListTests :many
-- status: draft, open (published, deadline ahead) or closed (published,
-- deadline passed), compared with now so the database clock never decides.
SELECT t.*,
  (SELECT count(*) FROM test_modules tm WHERE tm.test_id = t.id)::integer AS module_count,
  (SELECT count(*) FROM invitations i WHERE i.test_id = t.id)::integer AS invitation_count
FROM tests t
WHERE t.company_id = sqlc.arg(company_id)
  AND (sqlc.narg(status)::text IS NULL
    OR (sqlc.narg(status) = 'draft' AND t.status = 'draft')
    OR (sqlc.narg(status) = 'open' AND t.status = 'open' AND t.deadline_at > sqlc.arg(now)::timestamptz)
    OR (sqlc.narg(status) = 'closed' AND t.status = 'open' AND t.deadline_at <= sqlc.arg(now)::timestamptz))
  AND (sqlc.narg(cursor)::uuid IS NULL OR t.id < sqlc.narg(cursor))
ORDER BY t.id DESC
LIMIT sqlc.arg(row_limit);

-- name: UpdateTest :one
UPDATE tests SET name = $3, intro = $4, deadline_at = $5, sequential = $6
WHERE company_id = $1 AND id = $2
RETURNING *;

-- name: PublishTest :one
UPDATE tests SET status = 'open', published_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft'
RETURNING *;

-- name: DeleteDraftTest :execrows
DELETE FROM tests WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- ---------- test modules ----------

-- name: ListTestModules :many
SELECT * FROM test_modules WHERE company_id = $1 AND test_id = $2 ORDER BY position;

-- name: DeleteTestModules :exec
DELETE FROM test_modules WHERE company_id = $1 AND test_id = $2;

-- name: InsertTestModule :one
INSERT INTO test_modules (company_id, test_id, module_id, position, time_limit_sec, passing_grade, allowed_language_ids)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- ---------- candidates and invitations ----------

-- name: UpsertCandidate :one
-- Keeps an existing name unless it is empty.
INSERT INTO candidates (company_id, email, name) VALUES ($1, $2, $3)
ON CONFLICT (company_id, email) DO UPDATE
  SET name = CASE WHEN candidates.name = '' THEN EXCLUDED.name ELSE candidates.name END
RETURNING *;

-- name: CreateInvitation :one
-- Returns no row when the candidate is already invited to the test.
INSERT INTO invitations (company_id, test_id, candidate_id, token_hash, token_salt)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (test_id, candidate_id) DO NOTHING
RETURNING *;

-- name: GetInvitation :one
SELECT sqlc.embed(i), c.email, c.name AS candidate_name
FROM invitations i JOIN candidates c ON c.id = i.candidate_id
WHERE i.company_id = $1 AND i.id = $2;

-- name: ListInvitations :many
SELECT sqlc.embed(i), c.email, c.name AS candidate_name
FROM invitations i JOIN candidates c ON c.id = i.candidate_id
WHERE i.company_id = sqlc.arg(company_id) AND i.test_id = sqlc.arg(test_id)
  AND (sqlc.narg(status)::text IS NULL OR i.status = sqlc.narg(status))
  AND (sqlc.narg(cursor)::uuid IS NULL OR i.id < sqlc.narg(cursor))
ORDER BY i.id DESC
LIMIT sqlc.arg(row_limit);

-- name: CountInvitationsByStatus :many
SELECT status, count(*)::integer AS n
FROM invitations WHERE company_id = $1 AND test_id = $2
GROUP BY status;

-- name: MarkInvitationSent :one
UPDATE invitations
SET status = CASE WHEN status = 'pending' THEN 'sent' ELSE status END,
    sent_at = now(), send_count = send_count + 1, last_error = NULL
WHERE company_id = $1 AND id = $2
RETURNING *;

-- name: SetInvitationError :exec
UPDATE invitations SET last_error = $3 WHERE company_id = $1 AND id = $2;

-- name: SetInvitationToken :exec
UPDATE invitations SET token_hash = $3, token_salt = $4 WHERE company_id = $1 AND id = $2;

-- name: MarkInvitationStarted :execrows
UPDATE invitations SET status = 'started', started_at = coalesce(started_at, now())
WHERE company_id = $1 AND id = $2 AND status IN ('pending', 'sent');

-- name: MarkInvitationCompleted :execrows
UPDATE invitations
SET status = 'completed', started_at = coalesce(started_at, now()), completed_at = coalesce(completed_at, now())
WHERE company_id = $1 AND id = $2 AND status IN ('pending', 'sent', 'started');

-- name: GetInvitationByTokenHash :one
SELECT sqlc.embed(i), c.email, c.name AS candidate_name,
  t.name AS test_name, t.status AS test_status, t.deadline_at
FROM invitations i
JOIN candidates c ON c.id = i.candidate_id
JOIN tests t ON t.id = i.test_id
WHERE i.token_hash = $1;
