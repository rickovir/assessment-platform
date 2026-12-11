-- M6 Grading and Scoring queries. Every query filters on company_id.

-- ---------- code_submissions ----------

-- name: CreateSubmission :one
INSERT INTO code_submissions (company_id, answer_id, question_id, language_id, kind, source, custom_stdin)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetSubmission :one
SELECT * FROM code_submissions WHERE company_id = $1 AND id = $2;

-- name: GetSubmissionForUpdate :one
-- Locks the row so a re-grade and a finishing job cannot interleave.
SELECT * FROM code_submissions WHERE company_id = $1 AND id = $2 FOR UPDATE;

-- name: LatestSubmission :one
SELECT * FROM code_submissions
WHERE company_id = $1 AND answer_id = $2 AND kind = $3
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: RunStats :one
-- How many runs an answer has made and when the last one started, for the
-- Run limits (10 per question per attempt, one every 5 s).
SELECT count(*)::integer AS runs, COALESCE(max(created_at), 'epoch'::timestamptz)::timestamptz AS last_at
FROM code_submissions
WHERE company_id = $1 AND answer_id = $2 AND kind = 'run';

-- name: StartSubmission :execrows
-- Moves a queued (or retried running) submission to running at revision.
UPDATE code_submissions SET status = 'running'
WHERE company_id = $1 AND id = $2 AND revision = $3 AND status IN ('queued', 'running');

-- name: SetSubmissionBatch :execrows
-- Remembers the Judge0 batch, so a retried job polls it instead of running
-- the code again.
UPDATE code_submissions SET batch_id = $4
WHERE company_id = $1 AND id = $2 AND revision = $3 AND status = 'running';

-- name: FinishSubmission :one
UPDATE code_submissions
SET status = $4, score = $5, max_score = $6, error = $7, graded_at = $8, batch_id = NULL
WHERE company_id = $1 AND id = $2 AND revision = $3
RETURNING *;

-- name: RequeueSubmission :one
-- A re-grade: a new revision, queued, with the old result cleared.
UPDATE code_submissions
SET status = 'queued', revision = revision + 1, score = NULL, max_score = NULL, error = NULL,
    batch_id = NULL, graded_at = NULL
WHERE company_id = $1 AND id = $2
RETURNING *;

-- ---------- code_case_results ----------

-- name: DeleteCaseResults :exec
DELETE FROM code_case_results WHERE company_id = $1 AND submission_id = $2;

-- name: InsertCaseResult :exec
INSERT INTO code_case_results (
  company_id, submission_id, test_case_id, position, is_sample, weight, judge0_token, status,
  time_ms, memory_kb, stdout, stderr, compile_output, message, truncated
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: ListCaseResults :many
SELECT * FROM code_case_results
WHERE company_id = $1 AND submission_id = $2
ORDER BY position;
