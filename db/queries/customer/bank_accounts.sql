-- name: CreateBankAccount :one
INSERT INTO bank_accounts (
    customer_id,
    label,
    bank_name,
    bank_identifier,
    account_number,
    iban,
    correspondent_account,
    currency_code,
    state,
    valid_from,
    valid_to,
    created_at,
    updated_at
)
SELECT
    c.id,
    sqlc.arg(label),
    sqlc.arg(bank_name),
    sqlc.arg(bank_identifier),
    sqlc.arg(account_number),
    sqlc.arg(iban),
    sqlc.arg(correspondent_account),
    sqlc.arg(currency_code),
    sqlc.arg(state),
    sqlc.arg(valid_from),
    sqlc.arg(valid_to),
    sqlc.arg(created_at),
    sqlc.arg(updated_at)
FROM customers c
WHERE c.id = sqlc.arg(customer_id) AND c.company_id = sqlc.arg(company_id) AND c.state = 'active'
RETURNING id, customer_id, label, bank_name, bank_identifier, account_number, iban, correspondent_account, currency_code, state, valid_from, valid_to, created_at, updated_at;

-- name: GetBankAccountByID :one
SELECT
    ba.id,
    ba.customer_id,
    ba.label,
    ba.bank_name,
    ba.bank_identifier,
    ba.account_number,
    ba.iban,
    ba.correspondent_account,
    ba.currency_code,
    ba.state,
    ba.valid_from,
    ba.valid_to,
    ba.created_at,
    ba.updated_at
FROM bank_accounts ba
JOIN customers c ON c.id = ba.customer_id
WHERE ba.id = $1 AND ba.customer_id = $2 AND c.company_id = $3;

-- name: ListBankAccountsByCustomer :many
SELECT
    ba.id,
    ba.customer_id,
    ba.label,
    ba.bank_name,
    ba.bank_identifier,
    ba.account_number,
    ba.iban,
    ba.correspondent_account,
    ba.currency_code,
    ba.state,
    ba.valid_from,
    ba.valid_to,
    ba.created_at,
    ba.updated_at
FROM bank_accounts ba
JOIN customers c ON c.id = ba.customer_id
WHERE ba.customer_id = $1 AND c.company_id = $2
ORDER BY ba.valid_from DESC, ba.id;

-- name: UpdateBankAccount :one
UPDATE bank_accounts ba
SET
    label = sqlc.arg(label),
    bank_name = sqlc.arg(bank_name),
    bank_identifier = sqlc.arg(bank_identifier),
    account_number = sqlc.arg(account_number),
    iban = sqlc.arg(iban),
    correspondent_account = sqlc.arg(correspondent_account),
    currency_code = sqlc.arg(currency_code),
    updated_at = sqlc.arg(updated_at)
FROM customers c
WHERE ba.id = sqlc.arg(id)
  AND ba.customer_id = sqlc.arg(customer_id)
  AND c.id = ba.customer_id
  AND c.company_id = sqlc.arg(company_id)
  AND c.state = 'active'
  AND ba.state = 'active'
  AND (sqlc.narg('expected_updated_at')::timestamptz IS NULL OR ba.updated_at = sqlc.narg('expected_updated_at')::timestamptz)
RETURNING ba.id, ba.customer_id, ba.label, ba.bank_name, ba.bank_identifier, ba.account_number, ba.iban, ba.correspondent_account, ba.currency_code, ba.state, ba.valid_from, ba.valid_to, ba.created_at, ba.updated_at;

-- name: CloseBankAccount :one
UPDATE bank_accounts ba
SET valid_to = $1, state = 'closed', updated_at = $2
FROM customers c
WHERE ba.id = $3
  AND ba.customer_id = $4
  AND c.id = ba.customer_id
  AND c.company_id = $5
  AND c.state = 'active'
  AND ba.state = 'active'
  AND ba.valid_to IS NULL
RETURNING ba.id, ba.customer_id, ba.label, ba.bank_name, ba.bank_identifier, ba.account_number, ba.iban, ba.correspondent_account, ba.currency_code, ba.state, ba.valid_from, ba.valid_to, ba.created_at, ba.updated_at;

-- name: CloseActiveBankAccountsByCustomer :many
UPDATE bank_accounts ba
SET valid_to = $1, state = 'closed', updated_at = $1
FROM customers c
WHERE ba.customer_id = $2
  AND c.id = ba.customer_id
  AND c.company_id = $3
  AND c.state = 'archived'
  AND ba.state = 'active'
  AND ba.valid_to IS NULL
RETURNING ba.id, ba.customer_id, ba.label, ba.bank_name, ba.bank_identifier, ba.account_number, ba.iban, ba.correspondent_account, ba.currency_code, ba.state, ba.valid_from, ba.valid_to, ba.created_at, ba.updated_at;
