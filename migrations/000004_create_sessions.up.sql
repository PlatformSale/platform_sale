CREATE TABLE sessions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    token_hash bytea NOT NULL,
    user_id uuid NOT NULL,
    company_id uuid NOT NULL,
    created_at timestamptz NOT NULL,
    activated_at timestamptz NULL,
    last_seen_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz NULL,
    ip inet NULL,
    user_agent text NULL,
    CONSTRAINT sessions_user_company_fkey FOREIGN KEY (user_id, company_id) REFERENCES users (id, company_id) ON DELETE CASCADE,
    CONSTRAINT sessions_token_hash_key UNIQUE (token_hash)
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id) WHERE activated_at IS NOT NULL AND revoked_at IS NULL;

CREATE INDEX sessions_company_id_idx ON sessions (company_id) WHERE activated_at IS NOT NULL AND revoked_at IS NULL;
