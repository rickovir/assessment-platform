-- name: JobTablesExist :one
-- True once `app migrate up` has created River's tables.
SELECT (to_regclass('river_job') IS NOT NULL)::boolean AS exists;
