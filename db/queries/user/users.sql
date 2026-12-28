-- name: CreateUser :one
INSERT INTO users (company_id, email, state, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, company_id, email, state, created_at, updated_at;

-- name: GetUserByID :one
SELECT id, company_id, email, state, created_at, updated_at
FROM users
WHERE id = $1;

-- name: ListUsersByCompanyAndIDs :many
SELECT id, company_id, email, state, created_at, updated_at
FROM users
WHERE company_id = $1
  AND id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id;

-- name: GetUserByCompanyAndEmail :one
SELECT id, company_id, email, state, created_at, updated_at
FROM users
WHERE company_id = $1
  AND lower(email) = lower($2);

-- name: ListUsersByCompany :many
SELECT id, company_id, email, state, created_at, updated_at
FROM users
WHERE company_id = $1
ORDER BY created_at DESC, id
LIMIT $2 OFFSET $3;

-- name: UpdateUserState :one
UPDATE users
SET state = sqlc.arg(next_state), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state = sqlc.arg(current_state)
RETURNING id, company_id, email, state, created_at, updated_at;
