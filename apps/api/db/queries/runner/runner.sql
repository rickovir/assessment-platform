-- M5 Candidate Runner queries. Every query filters on company_id.

-- ---------- attempts ----------

-- name: CreateAttempt :execrows
-- Creates the invitation's attempt once; a second open does nothing.
INSERT INTO attempts (company_id, invitation_id, test_id)
VALUES ($1, $2, $3)
ON CONFLICT (invitation_id) DO NOTHING;

-- name: GetAttempt :one
SELECT * FROM attempts WHERE company_id = $1 AND id = $2;

-- name: GetAttemptForUpdate :one
-- Serialises module starts, submits and finishing for one attempt.
SELECT * FROM attempts WHERE company_id = $1 AND id = $2 FOR UPDATE;

-- name: GetAttemptByInvitation :one
SELECT * FROM attempts WHERE company_id = $1 AND invitation_id = $2;

-- name: FinishAttempt :execrows
UPDATE attempts
SET status = 'finished', finished_at = $3, finish_reason = $4,
    total_earned = $5, total_possible = $6, total_score = $7, passed = $8
WHERE company_id = $1 AND id = $2 AND status = 'in_progress';

-- name: SetAttemptTotals :exec
UPDATE attempts
SET total_earned = $3, total_possible = $4, total_score = $5, passed = $6
WHERE company_id = $1 AND id = $2 AND status = 'finished';

-- name: ListAttemptsByTest :many
SELECT * FROM attempts WHERE company_id = $1 AND test_id = $2 ORDER BY started_at, id;

-- ---------- module_attempts ----------

-- name: StartModuleAttempt :one
INSERT INTO module_attempts (company_id, attempt_id, test_module_id, started_at, deadline_at, question_order)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: CreateUnstartedModuleAttempt :one
-- A module the candidate never opened, recorded when the attempt finishes.
INSERT INTO module_attempts (company_id, attempt_id, test_module_id, submitted_at, submit_reason,
                             earned, max_score, score, passed)
VALUES ($1, $2, $3, $4, 'not_started', $5, $6, $7, $8)
RETURNING *;

-- name: ListModuleAttempts :many
SELECT * FROM module_attempts WHERE company_id = $1 AND attempt_id = $2 ORDER BY created_at, id;

-- name: GetModuleAttempt :one
SELECT * FROM module_attempts WHERE company_id = $1 AND id = $2;

-- name: SubmitModuleAttempt :execrows
UPDATE module_attempts
SET submitted_at = $3, submit_reason = $4, earned = $5, max_score = $6, score = $7, passed = $8
WHERE company_id = $1 AND id = $2 AND submitted_at IS NULL;

-- name: SetModuleScore :exec
UPDATE module_attempts
SET earned = $3, max_score = $4, score = $5, passed = $6
WHERE company_id = $1 AND id = $2 AND submitted_at IS NOT NULL;

-- ---------- answers ----------

-- name: SaveAnswer :one
-- Autosave: writes the response and keeps the larger time spent.
INSERT INTO answers (company_id, module_attempt_id, question_id, response, time_spent_sec)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (module_attempt_id, question_id) DO UPDATE
SET response = EXCLUDED.response,
    time_spent_sec = GREATEST(answers.time_spent_sec, EXCLUDED.time_spent_sec)
RETURNING *;

-- name: EnsureAnswer :one
-- The question's answer, created blank when the candidate never saved one.
INSERT INTO answers (company_id, module_attempt_id, question_id)
VALUES ($1, $2, $3)
ON CONFLICT (module_attempt_id, question_id) DO UPDATE SET module_attempt_id = answers.module_attempt_id
RETURNING *;

-- name: ListAnswers :many
SELECT * FROM answers WHERE company_id = $1 AND module_attempt_id = $2 ORDER BY created_at, id;

-- name: ListAttemptAnswers :many
SELECT a.* FROM answers a
JOIN module_attempts m ON m.company_id = a.company_id AND m.id = a.module_attempt_id
WHERE a.company_id = $1 AND m.attempt_id = $2
ORDER BY a.created_at, a.id;

-- name: GetAnswer :one
SELECT * FROM answers WHERE company_id = $1 AND id = $2;

-- name: SetAnswerScore :exec
UPDATE answers SET score = $3 WHERE company_id = $1 AND id = $2;

-- ---------- idempotency_keys ----------

-- name: GetIdempotencyKey :one
SELECT * FROM idempotency_keys WHERE company_id = $1 AND attempt_id = $2 AND key = $3;

-- name: SaveIdempotencyKey :exec
INSERT INTO idempotency_keys (company_id, attempt_id, key, status_code, body)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (attempt_id, key) DO NOTHING;
