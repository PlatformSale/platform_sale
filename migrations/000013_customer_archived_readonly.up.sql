DROP INDEX customers_business_line_email_key;

CREATE UNIQUE INDEX customers_business_line_email_key
    ON customers (business_line_id, lower(email))
    WHERE state = 'active' AND email IS NOT NULL;

DROP INDEX customers_business_line_tax_id_key;

CREATE UNIQUE INDEX customers_business_line_tax_id_key
    ON customers (business_line_id, tax_id)
    WHERE state = 'active' AND tax_id IS NOT NULL;
