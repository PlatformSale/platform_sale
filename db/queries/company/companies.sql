-- name: CreateCompany :one
INSERT INTO companies (name, domain, state, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, name, domain, created_at, updated_at, state;

-- name: GetCompanyByID :one
SELECT id, name, domain, created_at, updated_at, state
FROM companies
WHERE id = $1;

-- name: GetCompanyByDomain :one
SELECT id, name, domain, created_at, updated_at, state
FROM companies
WHERE lower(domain) = lower($1);

-- name: ListCompanies :many
SELECT id, name, domain, created_at, updated_at, state
FROM companies
ORDER BY created_at DESC, id
LIMIT $1 OFFSET $2;

-- name: UpdateCompanyState :one
UPDATE companies
SET state = sqlc.arg(next_state), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND state = sqlc.arg(current_state)
RETURNING id, name, domain, created_at, updated_at, state;
