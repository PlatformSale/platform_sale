CREATE TABLE bank_accounts (
    id                    uuid PRIMARY KEY DEFAULT uuidv7(),
    customer_id           uuid NOT NULL,
    label                 varchar(100) NULL,
    bank_name             varchar(255) NOT NULL,
    bank_identifier       varchar(32)  NULL,
    account_number        varchar(64)  NOT NULL,
    iban                  varchar(34)  NULL,
    correspondent_account varchar(64)  NULL,
    currency_code         varchar(3)   NOT NULL,
    state                 varchar(20)  NOT NULL,
    valid_from            timestamptz NOT NULL,
    valid_to              timestamptz NULL,
    created_at            timestamptz NOT NULL,
    updated_at            timestamptz NOT NULL,

    CONSTRAINT bank_accounts_customer_id_fkey
        FOREIGN KEY (customer_id) REFERENCES customers (id) ON DELETE CASCADE
);

CREATE INDEX bank_accounts_customer_id_idx ON bank_accounts (customer_id);

CREATE INDEX bank_accounts_customer_valid_idx ON bank_accounts (customer_id, valid_to);
