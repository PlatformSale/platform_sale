-- name: CreateBusinessLine :one
INSERT INTO business_lines (company_id, name, state, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, company_id, name, state, created_at, updated_at;

-- name: GetBusinessLineByID :one
SELECT id, company_id, name, state, created_at, updated_at
FROM business_lines
WHERE id = $1;

-- name: GetDefaultBusinessLine :one
SELECT id, company_id, name, state, created_at, updated_at
FROM business_lines
WHERE company_id = $1 AND state = 'active'
ORDER BY created_at, id
LIMIT 1;

-- name: ListBusinessLinesByCompany :many
SELECT id, company_id, name, state, created_at, updated_at
FROM business_lines
WHERE company_id = $1
ORDER BY created_at, id;

-- name: UpdateBusinessLineState :one
UPDATE business_lines
SET state = sqlc.arg(next_state), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND company_id = sqlc.arg(company_id) AND state = sqlc.arg(current_state)
RETURNING id, company_id, name, state, created_at, updated_at;
