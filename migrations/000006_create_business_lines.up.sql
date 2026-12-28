CREATE TABLE business_lines (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    company_id uuid NOT NULL,
    name       varchar(255) NOT NULL,
    state      varchar(20)  NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,

    CONSTRAINT business_lines_company_id_fkey
        FOREIGN KEY (company_id) REFERENCES companies (id) ON DELETE CASCADE,
    CONSTRAINT business_lines_id_company_id_key UNIQUE (id, company_id)
);

CREATE INDEX business_lines_company_id_idx ON business_lines (company_id);
