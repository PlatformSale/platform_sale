-- Restores the original full-table unique indexes from 000007_create_customers.
-- This fails if a partial-index lifetime accumulated an active and an archived
-- customer with the same email or tax_id (allowed by the partial indexes).
-- Fix the data manually (archive the duplicate or change its email/tax_id)
-- before rolling back; this situation is not automated.
DROP INDEX customers_business_line_email_key;

CREATE UNIQUE INDEX customers_business_line_email_key
    ON customers (business_line_id, lower(email))
    WHERE email IS NOT NULL;

DROP INDEX customers_business_line_tax_id_key;

CREATE UNIQUE INDEX customers_business_line_tax_id_key
    ON customers (business_line_id, tax_id)
    WHERE tax_id IS NOT NULL;
