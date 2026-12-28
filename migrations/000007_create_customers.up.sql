CREATE TABLE customers (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    company_id       uuid NOT NULL,
    business_line_id uuid NOT NULL,
    kind             varchar(20)  NOT NULL,
    name             varchar(255) NOT NULL,
    email            varchar(255) NULL,
    tax_id           varchar(64)  NULL,
    state            varchar(20)  NOT NULL,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL,

    CONSTRAINT customers_company_id_fkey
        FOREIGN KEY (company_id) REFERENCES companies (id) ON DELETE CASCADE,
    CONSTRAINT customers_business_line_id_fkey
        FOREIGN KEY (business_line_id) REFERENCES business_lines (id) ON DELETE CASCADE,
    CONSTRAINT customers_id_company_id_key
        UNIQUE (id, company_id, business_line_id)
);

CREATE INDEX customers_company_id_idx ON customers (company_id);

CREATE INDEX customers_business_line_id_idx ON customers (business_line_id);

CREATE INDEX customers_business_line_created_idx
    ON customers (business_line_id, created_at DESC, id);

CREATE UNIQUE INDEX customers_business_line_email_key
    ON customers (business_line_id, lower(email))
    WHERE email IS NOT NULL;

CREATE UNIQUE INDEX customers_business_line_tax_id_key
    ON customers (business_line_id, tax_id)
    WHERE tax_id IS NOT NULL;

CREATE TABLE customer_company_details (
    id                  uuid PRIMARY KEY DEFAULT uuidv7(),
    legal_name          varchar(255) NOT NULL,
    legal_name_short    varchar(255) NULL,
    registration_number varchar(64)  NULL,
    country_code        varchar(2)   NULL,

    CONSTRAINT customer_company_details_id_fkey
        FOREIGN KEY (id) REFERENCES customers (id) ON DELETE CASCADE
);

CREATE TABLE customer_individual_details (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    first_name  varchar(255) NOT NULL,
    last_name   varchar(255) NOT NULL,
    middle_name varchar(255) NULL,
    birth_date  date         NULL,

    CONSTRAINT customer_individual_details_id_fkey
        FOREIGN KEY (id) REFERENCES customers (id) ON DELETE CASCADE
);
