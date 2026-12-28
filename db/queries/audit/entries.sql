-- name: CreateAuditEntry :one
INSERT INTO audit_log (company_id, actor_type, actor_id, root_entity_type, root_entity_id, entity_type, entity_id, action, changes, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, company_id, actor_type, actor_id, root_entity_type, root_entity_id, entity_type, entity_id, action, changes, created_at;

-- name: ListAuditEntries :many
SELECT id, company_id, actor_type, actor_id, root_entity_type, root_entity_id, entity_type, entity_id, action, changes, created_at
FROM audit_log
WHERE company_id = sqlc.arg(company_id)
  AND (sqlc.arg(root_entity_type)::text = '' OR root_entity_type = sqlc.arg(root_entity_type)::text)
  AND (sqlc.arg(root_entity_id)::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR root_entity_id = sqlc.arg(root_entity_id)::uuid)
  AND (sqlc.arg(entity_type)::text = '' OR entity_type = sqlc.arg(entity_type)::text)
  AND (sqlc.arg(entity_id)::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR entity_id = sqlc.arg(entity_id)::uuid)
ORDER BY created_at DESC, id
LIMIT sqlc.arg(limit) OFFSET sqlc.arg(offset);

-- name: CountAuditEntries :one
SELECT COUNT(*)
FROM audit_log
WHERE company_id = sqlc.arg(company_id)
  AND (sqlc.arg(root_entity_type)::text = '' OR root_entity_type = sqlc.arg(root_entity_type)::text)
  AND (sqlc.arg(root_entity_id)::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR root_entity_id = sqlc.arg(root_entity_id)::uuid)
  AND (sqlc.arg(entity_type)::text = '' OR entity_type = sqlc.arg(entity_type)::text)
  AND (sqlc.arg(entity_id)::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR entity_id = sqlc.arg(entity_id)::uuid);
