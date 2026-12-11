-- M1 Identity queries. Reads of company-owned rows always filter on company_id.

-- name: CreateCompany :one
INSERT INTO companies (name, slug) VALUES ($1, $2)
RETURNING id, name, slug, created_at;

-- name: GetCompany :one
SELECT id, name, slug, created_at FROM companies WHERE id = $1;

-- name: CreateUser :one
INSERT INTO users (company_id, email, password_hash, name) VALUES ($1, $2, $3, $4)
RETURNING id, company_id, email, name, last_login_at, created_at;

-- name: GetUserByEmail :one
-- Sign-in only: the one lookup that is not company-scoped, because the
-- company is not known until the user is found.
SELECT id, company_id, email, password_hash, name, last_login_at, created_at
FROM users WHERE email = $1;

-- name: GetUserInCompany :one
SELECT id, company_id, email, name, last_login_at, created_at
FROM users WHERE company_id = $1 AND id = $2;

-- name: SetLastLogin :exec
UPDATE users SET last_login_at = $2 WHERE id = $1;

-- name: InsertRefreshToken :exec
INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3);

-- name: GetRefreshTokenForUpdate :one
-- Locks the token row so two concurrent refreshes cannot both rotate it.
SELECT rt.id, rt.user_id, u.company_id, rt.expires_at, rt.revoked_at
FROM refresh_tokens rt
JOIN users u ON u.id = rt.user_id
WHERE rt.token_hash = $1
FOR UPDATE OF rt;

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeUserRefreshTokens :exec
UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL;
