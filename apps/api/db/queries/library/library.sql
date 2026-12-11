-- M3 Content Library queries. Every query that touches a company-owned row
-- filters on company_id; options and test cases are reached through their
-- question's company_id.

-- ---------- languages (global) ----------

-- name: ListLanguages :many
SELECT id, slug, display_name, judge0_id, monaco_mode, enabled
FROM languages
WHERE enabled OR NOT sqlc.arg(enabled_only)::boolean
ORDER BY id;

-- name: GetLanguage :one
SELECT id, slug, display_name, judge0_id, monaco_mode, enabled
FROM languages WHERE id = $1;

-- ---------- modules ----------

-- name: CreateModule :one
INSERT INTO modules (company_id, type, name, complexity, total_time_sec, tags, intro, settings, copied_from, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetModule :one
SELECT * FROM modules WHERE company_id = $1 AND id = $2;

-- name: GetModuleForUpdate :one
-- Locks the module row, so an edit and LockModule cannot interleave: an edit
-- that passed the locked check commits before the lock is taken, or waits.
SELECT * FROM modules WHERE company_id = $1 AND id = $2 FOR UPDATE;

-- name: ListModules :many
SELECT m.*, (SELECT count(*) FROM questions q WHERE q.module_id = m.id)::integer AS question_count
FROM modules m
WHERE m.company_id = sqlc.arg(company_id)
  AND (sqlc.arg(include_archived)::boolean OR m.archived_at IS NULL)
  AND (sqlc.narg(type)::text IS NULL OR m.type = sqlc.narg(type))
  AND (sqlc.narg(tag)::text IS NULL OR m.tags @> ARRAY[sqlc.narg(tag)::text])
  AND (sqlc.narg(query)::text IS NULL OR m.name ILIKE '%' || sqlc.narg(query) || '%')
  AND (sqlc.narg(cursor)::uuid IS NULL OR m.id < sqlc.narg(cursor))
ORDER BY m.id DESC
LIMIT sqlc.arg(row_limit);

-- name: UpdateModule :one
UPDATE modules
SET name = $3, complexity = $4, total_time_sec = $5, tags = $6, intro = $7, settings = $8
WHERE company_id = $1 AND id = $2
RETURNING *;

-- name: ArchiveModule :one
UPDATE modules SET archived_at = coalesce(archived_at, now())
WHERE company_id = $1 AND id = $2
RETURNING *;

-- name: LockModule :one
UPDATE modules SET locked_at = coalesce(locked_at, now())
WHERE company_id = $1 AND id = $2
RETURNING *;

-- ---------- questions ----------

-- name: CreateQuestion :one
INSERT INTO questions (
  company_id, module_id, position, body, image_url, max_score, explanation, config,
  reference_source, reference_language_id, compare_mode, cpu_time_ms, memory_kb,
  verify_status, verify_result, verified_at
) VALUES (
  sqlc.arg(company_id), sqlc.arg(module_id),
  (SELECT coalesce(max(position) + 1, 0) FROM questions WHERE module_id = sqlc.arg(module_id)),
  sqlc.arg(body), sqlc.narg(image_url), sqlc.arg(max_score), sqlc.arg(explanation), sqlc.arg(config),
  sqlc.arg(reference_source), sqlc.narg(reference_language_id), sqlc.arg(compare_mode),
  sqlc.narg(cpu_time_ms), sqlc.narg(memory_kb),
  sqlc.arg(verify_status), sqlc.narg(verify_result), sqlc.narg(verified_at)
)
RETURNING *;

-- name: GetQuestion :one
SELECT * FROM questions WHERE company_id = $1 AND id = $2;

-- name: ListQuestions :many
SELECT * FROM questions WHERE company_id = $1 AND module_id = $2 ORDER BY position, id;

-- name: UpdateQuestion :one
UPDATE questions
SET body = sqlc.arg(body), image_url = sqlc.narg(image_url), max_score = sqlc.arg(max_score),
    explanation = sqlc.arg(explanation), config = sqlc.arg(config),
    reference_source = sqlc.arg(reference_source), reference_language_id = sqlc.narg(reference_language_id),
    compare_mode = sqlc.arg(compare_mode), cpu_time_ms = sqlc.narg(cpu_time_ms), memory_kb = sqlc.narg(memory_kb),
    revision = sqlc.arg(revision), verify_status = sqlc.arg(verify_status),
    verify_result = sqlc.narg(verify_result), verified_at = sqlc.narg(verified_at)
WHERE company_id = sqlc.arg(company_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: DeleteQuestion :execrows
DELETE FROM questions WHERE company_id = $1 AND id = $2;

-- name: SetVerifyPending :one
UPDATE questions SET verify_status = 'pending', verify_result = NULL, verified_at = NULL
WHERE company_id = $1 AND id = $2
RETURNING *;

-- name: SetVerifyResult :execrows
-- Records a verify job's outcome only if the question has not changed since
-- the job started (same revision, still pending).
UPDATE questions
SET verify_status = sqlc.arg(verify_status), verify_result = sqlc.narg(verify_result), verified_at = sqlc.narg(verified_at)
WHERE company_id = sqlc.arg(company_id) AND id = sqlc.arg(id)
  AND revision = sqlc.arg(revision) AND verify_status = 'pending';

-- ---------- options ----------

-- name: ListOptions :many
SELECT o.id, o.question_id, o.label, o.body, o.is_correct
FROM question_options o
JOIN questions q ON q.id = o.question_id
WHERE q.company_id = sqlc.arg(company_id) AND o.question_id = ANY(sqlc.arg(question_ids)::uuid[])
ORDER BY o.question_id, o.label;

-- name: DeleteOptions :exec
-- Callers first load the question with its company_id.
DELETE FROM question_options WHERE question_id = $1;

-- name: InsertOption :exec
INSERT INTO question_options (question_id, label, body, is_correct) VALUES ($1, $2, $3, $4);

-- ---------- test cases ----------

-- name: ListTestCases :many
SELECT t.id, t.question_id, t.position, t.stdin, t.expected_output, t.weight, t.is_sample
FROM test_cases t
JOIN questions q ON q.id = t.question_id
WHERE q.company_id = sqlc.arg(company_id) AND t.question_id = ANY(sqlc.arg(question_ids)::uuid[])
ORDER BY t.question_id, t.position;

-- name: DeleteTestCases :exec
-- Callers first load the question with its company_id.
DELETE FROM test_cases WHERE question_id = $1;

-- name: InsertTestCase :exec
INSERT INTO test_cases (question_id, position, stdin, expected_output, weight, is_sample)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: CountQuestions :one
SELECT count(*)::integer FROM questions WHERE company_id = $1 AND module_id = $2;
