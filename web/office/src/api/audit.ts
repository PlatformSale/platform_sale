import { apiRequest } from './client';
import { OFFICE_API_PREFIX } from './officePaths';

export type AuditActorType = 'user' | 'api_key' | 'job' | 'system';

// Each change maps a field name to its value. The backend currently writes
// every change as a [from, to] pair (see internal/registration/audit.go
// newAuditEntry), but that is an implicit cross-stack contract, so the value
// type stays open and rendering must not assume a pair shape.
export type AuditChanges = Record<string, unknown>;

export interface AuditEntry {
  id: string;
  actor_type: AuditActorType;
  actor_id: string | null;
  actor_label?: string | null;
  root_entity_type: string;
  root_entity_id: string;
  entity_type: string;
  entity_id: string;
  action: string;
  changes: AuditChanges;
  created_at: string;
}

export interface AuditListParams {
  limit?: number;
  offset?: number;
}

export interface AuditListResponse {
  entries: AuditEntry[];
  total: number;
  limit: number;
  offset: number;
}

export async function listAuditEntries({ limit, offset }: AuditListParams = {}): Promise<AuditListResponse> {
  const query = new URLSearchParams();
  if (limit !== undefined) {
    query.set('limit', String(limit));
  }
  if (offset !== undefined) {
    query.set('offset', String(offset));
  }

  const queryString = query.toString();
  return apiRequest<AuditListResponse>(`${OFFICE_API_PREFIX}/audit${queryString ? `?${queryString}` : ''}`);
}
