CREATE TABLE api_keys (
    id                 uuid PRIMARY KEY DEFAULT uuidv7(),
    company_id         uuid NOT NULL,
    name               varchar(100) NOT NULL,
    key_id             varchar(32) NOT NULL,
    secret_hash        bytea NOT NULL,
    scopes             text[] NOT NULL,
    created_by_user_id uuid NOT NULL,
    created_at         timestamptz NOT NULL,
    expires_at         timestamptz NULL,
    revoked_at         timestamptz NULL,
    last_used_at       timestamptz NULL,

    CONSTRAINT api_keys_company_id_fkey
        FOREIGN KEY (company_id) REFERENCES companies (id) ON DELETE CASCADE,
    CONSTRAINT api_keys_created_by_user_fkey
        FOREIGN KEY (created_by_user_id, company_id) REFERENCES users (id, company_id) ON DELETE CASCADE,
    CONSTRAINT api_keys_key_id_key
        UNIQUE (key_id),
    CONSTRAINT api_keys_name_check
        CHECK (btrim(name) <> ''),
    CONSTRAINT api_keys_scopes_check
        CHECK (cardinality(scopes) > 0)
);

CREATE INDEX api_keys_company_created_idx
    ON api_keys (company_id, created_at DESC, id);
