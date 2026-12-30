-- name: CreateAPIKey :one
INSERT INTO api_keys (company_id, name, key_id, secret_hash, scopes, created_by_user_id, created_at, expires_at, business_line_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, company_id, name, key_id, secret_hash, scopes, created_by_user_id, created_at, expires_at, revoked_at, last_used_at, business_line_id;

-- name: GetAPIKeyByIDAndCompany :one
SELECT id, company_id, name, key_id, secret_hash, scopes, created_by_user_id, created_at, expires_at, revoked_at, last_used_at, business_line_id
FROM api_keys
WHERE id = $1
  AND company_id = $2;

-- name: GetAPIKeyByKeyIDAndCompany :one
SELECT id, company_id, name, key_id, secret_hash, scopes, created_by_user_id, created_at, expires_at, revoked_at, last_used_at, business_line_id
FROM api_keys
WHERE key_id = $1
  AND company_id = $2;

-- name: ListAPIKeysByCompany :many
SELECT id, company_id, name, key_id, secret_hash, scopes, created_by_user_id, created_at, expires_at, revoked_at, last_used_at, business_line_id
FROM api_keys
WHERE company_id = $1
ORDER BY created_at DESC, id;

-- name: ListAPIKeyNamesByCompanyAndIDs :many
SELECT id, name
FROM api_keys
WHERE company_id = $1
  AND id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id;

-- name: RevokeAPIKey :one
UPDATE api_keys
SET revoked_at = sqlc.arg(revoked_at)
WHERE id = sqlc.arg(id)
  AND company_id = sqlc.arg(company_id)
  AND revoked_at IS NULL
RETURNING id, company_id, name, key_id, secret_hash, scopes, created_by_user_id, created_at, expires_at, revoked_at, last_used_at, business_line_id;

-- name: UpdateAPIKeyLastUsed :exec
UPDATE api_keys
SET last_used_at = sqlc.arg(last_used_at)
WHERE id = sqlc.arg(id);
