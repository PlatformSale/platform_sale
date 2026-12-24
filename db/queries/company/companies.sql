-- name: CreateCompany :one
INSERT INTO companies (name, domain, created_at, updated_at)
VALUES ($1, $2, $3, $4)
RETURNING id, name, domain, created_at, updated_at;

-- name: GetCompanyByID :one
SELECT id, name, domain, created_at, updated_at
FROM companies
WHERE id = $1;

-- name: GetCompanyByDomain :one
SELECT id, name, domain, created_at, updated_at
FROM companies
WHERE lower(domain) = lower($1);

-- name: ListCompanies :many
SELECT id, name, domain, created_at, updated_at
FROM companies
ORDER BY created_at DESC, id
LIMIT $1 OFFSET $2;
