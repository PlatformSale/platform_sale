-- name: CreateAuditEntry :one
INSERT INTO audit_logs (company_id, actor_type, actor_id, root_entity_type, root_entity_id, entity_type, entity_id, action, changes, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, company_id, actor_type, actor_id, root_entity_type, root_entity_id, entity_type, entity_id, action, changes, created_at;

-- name: ListAuditEntries :many
SELECT id, company_id, actor_type, actor_id, root_entity_type, root_entity_id, entity_type, entity_id, action, changes, created_at
FROM audit_logs
WHERE company_id = sqlc.arg(company_id)
  AND (sqlc.narg(root_entity_type)::text IS NULL OR root_entity_type = sqlc.narg(root_entity_type)::text)
  AND (sqlc.narg(root_entity_id)::uuid IS NULL OR root_entity_id = sqlc.narg(root_entity_id)::uuid)
  AND (sqlc.narg(entity_type)::text IS NULL OR entity_type = sqlc.narg(entity_type)::text)
  AND (sqlc.narg(entity_id)::uuid IS NULL OR entity_id = sqlc.narg(entity_id)::uuid)
ORDER BY created_at DESC, id
LIMIT sqlc.arg(limit) OFFSET sqlc.arg(offset);

-- name: CountAuditEntries :one
SELECT COUNT(*)
FROM audit_logs
WHERE company_id = sqlc.arg(company_id)
  AND (sqlc.narg(root_entity_type)::text IS NULL OR root_entity_type = sqlc.narg(root_entity_type)::text)
  AND (sqlc.narg(root_entity_id)::uuid IS NULL OR root_entity_id = sqlc.narg(root_entity_id)::uuid)
  AND (sqlc.narg(entity_type)::text IS NULL OR entity_type = sqlc.narg(entity_type)::text)
  AND (sqlc.narg(entity_id)::uuid IS NULL OR entity_id = sqlc.narg(entity_id)::uuid);
