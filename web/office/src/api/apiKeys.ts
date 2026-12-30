import { apiRequest } from './client';
import { OFFICE_API_PREFIX } from './officePaths';

export type APIKeyState = 'active' | 'revoked' | 'expired';

export interface APIKey {
  id: string;
  name: string;
  key_id: string;
  key_prefix: string;
  scopes: string[];
  state: APIKeyState;
  created_by_user_id: string;
  created_at: string;
  expires_at: string | null;
  revoked_at: string | null;
  last_used_at: string | null;
  business_line_id: string | null;
}

export interface APIKeyListResponse {
  api_keys: APIKey[];
  available_scopes: string[];
}

export interface APIKeyResponse {
  api_key: APIKey;
}

export interface CreateAPIKeyResponse {
  api_key: APIKey;
  secret: string;
}

export interface CreateAPIKeyPayload {
  name: string;
  scopes: string[];
  expires_at?: string | null;
  business_line_id?: string | null;
}

export async function listAPIKeys(): Promise<APIKeyListResponse> {
  return apiRequest<APIKeyListResponse>(`${OFFICE_API_PREFIX}/api-keys`);
}

export async function createAPIKey(payload: CreateAPIKeyPayload): Promise<CreateAPIKeyResponse> {
  return apiRequest<CreateAPIKeyResponse>(`${OFFICE_API_PREFIX}/api-keys`, {
    method: 'POST',
    body: payload,
  });
}

export async function revokeAPIKey(id: string): Promise<APIKeyResponse> {
  return apiRequest<APIKeyResponse>(`${OFFICE_API_PREFIX}/api-keys/${encodeURIComponent(id)}/revoke`, {
    method: 'POST',
  });
}
