-- name: CreateCustomer :one
INSERT INTO customers (company_id, business_line_id, kind, name, email, tax_id, state, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, company_id, business_line_id, kind, name, email, tax_id, state, created_at, updated_at;

-- name: CreateCompanyDetails :one
INSERT INTO customer_company_details (id, legal_name, legal_name_short, registration_number, country_code)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, legal_name, legal_name_short, registration_number, country_code;

-- name: CreateIndividualDetails :one
INSERT INTO customer_individual_details (id, first_name, last_name, middle_name, birth_date)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, first_name, last_name, middle_name, birth_date;

-- name: GetCustomerByID :one
SELECT id, company_id, business_line_id, kind, name, email, tax_id, state, created_at, updated_at
FROM customers
WHERE id = $1 AND company_id = $2;

-- name: GetCustomerByIDForBusinessLine :one
SELECT id, company_id, business_line_id, kind, name, email, tax_id, state, created_at, updated_at
FROM customers
WHERE id = $1 AND company_id = $2 AND business_line_id = $3;

-- name: GetCompanyDetailsByID :one
SELECT id, legal_name, legal_name_short, registration_number, country_code
FROM customer_company_details
WHERE id = $1;

-- name: GetIndividualDetailsByID :one
SELECT id, first_name, last_name, middle_name, birth_date
FROM customer_individual_details
WHERE id = $1;

-- name: ListCustomersByBusinessLine :many
SELECT id, company_id, business_line_id, kind, name, email, tax_id, state, created_at, updated_at
FROM customers
WHERE company_id = $1 AND business_line_id = $2
ORDER BY created_at DESC, id
LIMIT $3 OFFSET $4;

-- name: UpdateCustomerState :one
UPDATE customers
SET state = $1, updated_at = $2
WHERE id = $3 AND company_id = $4 AND state = $5
RETURNING id, company_id, business_line_id, kind, name, email, tax_id, state, created_at, updated_at;

-- name: UpdateCustomer :one
UPDATE customers
SET name = $1, email = $2, tax_id = $3, updated_at = $4
WHERE id = $5 AND company_id = $6 AND state = 'active'
  AND (sqlc.narg('expected_updated_at')::timestamptz IS NULL OR updated_at = sqlc.narg('expected_updated_at')::timestamptz)
RETURNING id, company_id, business_line_id, kind, name, email, tax_id, state, created_at, updated_at;

-- name: UpdateCompanyDetails :one
UPDATE customer_company_details
SET legal_name = $1, legal_name_short = $2, registration_number = $3, country_code = $4
WHERE id = $5
RETURNING id, legal_name, legal_name_short, registration_number, country_code;

-- name: UpdateIndividualDetails :one
UPDATE customer_individual_details
SET first_name = $1, last_name = $2, middle_name = $3, birth_date = $4
WHERE id = $5
RETURNING id, first_name, last_name, middle_name, birth_date;

-- name: BusinessLineBelongsToCompany :one
SELECT EXISTS (
    SELECT 1 FROM business_lines WHERE id = $1 AND company_id = $2
) AS ok;

-- name: CountCustomersByBusinessLine :one
SELECT COUNT(*)
FROM customers
WHERE company_id = $1 AND business_line_id = $2;
