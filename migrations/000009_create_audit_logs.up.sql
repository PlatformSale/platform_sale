CREATE TABLE audit_logs (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    company_id       uuid NOT NULL,
    actor_type       varchar(20) NOT NULL,
    actor_id         text NULL,
    root_entity_type varchar(50) NOT NULL,
    root_entity_id   uuid NOT NULL,
    entity_type      varchar(50) NOT NULL,
    entity_id        uuid NOT NULL,
    action           varchar(32) NOT NULL,
    changes          jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at       timestamptz NOT NULL,

    CONSTRAINT audit_logs_company_id_fkey
        FOREIGN KEY (company_id) REFERENCES companies (id) ON DELETE CASCADE,
    CONSTRAINT audit_logs_actor_check
        CHECK (
            (actor_type = 'system' AND actor_id IS NULL)
            OR (actor_type <> 'system' AND actor_id IS NOT NULL AND actor_id <> '')
        )
);

CREATE INDEX audit_logs_company_created_idx
    ON audit_logs (company_id, created_at DESC, id);

CREATE INDEX audit_logs_root_entity_idx
    ON audit_logs (company_id, root_entity_type, root_entity_id, created_at DESC, id);

CREATE INDEX audit_logs_entity_idx
    ON audit_logs (company_id, entity_type, entity_id, created_at DESC, id);
