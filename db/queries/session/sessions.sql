-- name: CreateSession :one
INSERT INTO sessions (user_id, company_id, token_hash, created_at, last_seen_at, expires_at, ip, user_agent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, user_id, company_id, token_hash, created_at, activated_at, last_seen_at, expires_at, revoked_at, ip, user_agent;

-- name: GetSessionByID :one
SELECT id, user_id, company_id, token_hash, created_at, activated_at, last_seen_at, expires_at, revoked_at, ip, user_agent
FROM sessions
WHERE id = $1;

-- name: GetSessionByTokenHash :one
SELECT id, user_id, company_id, token_hash, created_at, activated_at, last_seen_at, expires_at, revoked_at, ip, user_agent
FROM sessions
WHERE token_hash = $1
  AND company_id = $2;

-- name: ActivateSession :one
UPDATE sessions
SET token_hash = sqlc.arg(new_token_hash),
    activated_at = sqlc.arg(activated_at),
    last_seen_at = sqlc.arg(last_seen_at),
    expires_at = sqlc.arg(expires_at)
WHERE token_hash = sqlc.arg(link_token_hash)
  AND company_id = sqlc.arg(company_id)
  AND activated_at IS NULL
  AND revoked_at IS NULL
  AND expires_at > sqlc.arg(now)
RETURNING id, user_id, company_id, token_hash, created_at, activated_at, last_seen_at, expires_at, revoked_at, ip, user_agent;

-- name: UpdateSessionLastSeen :exec
UPDATE sessions
SET last_seen_at = sqlc.arg(last_seen_at)
WHERE id = sqlc.arg(id);

-- name: RevokeSession :one
UPDATE sessions
SET revoked_at = sqlc.arg(revoked_at)
WHERE id = sqlc.arg(id) AND revoked_at IS NULL
RETURNING id, user_id, company_id, token_hash, created_at, activated_at, last_seen_at, expires_at, revoked_at, ip, user_agent;
