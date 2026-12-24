CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    email varchar(255) NOT NULL,
    state varchar(20) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT users_company_id_fkey FOREIGN KEY (company_id) REFERENCES companies (id) ON DELETE CASCADE,
    CONSTRAINT users_state_check CHECK (state IN ('inactive', 'active'))
);

CREATE INDEX users_company_id_idx ON users (company_id);

CREATE UNIQUE INDEX users_company_id_email_key ON users (company_id, lower(email));
