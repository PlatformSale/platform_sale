import { apiRequest } from './client';
import { OFFICE_API_PREFIX } from './officePaths';

export type BusinessLineState = 'active' | 'archived';

export interface BusinessLine {
  id: string;
  name: string;
  state: BusinessLineState;
  created_at: string;
  updated_at: string;
}

export interface BusinessLineListResponse {
  business_lines: BusinessLine[];
}

export interface BusinessLineResponse {
  business_line: BusinessLine;
}

export interface CreateBusinessLinePayload {
  name: string;
}

export interface UpdateBusinessLinePayload {
  name: string;
  expected_updated_at?: string;
}

export async function listBusinessLines(): Promise<BusinessLineListResponse> {
  return apiRequest<BusinessLineListResponse>(`${OFFICE_API_PREFIX}/business-lines`);
}

export async function createBusinessLine(payload: CreateBusinessLinePayload): Promise<BusinessLineResponse> {
  return apiRequest<BusinessLineResponse>(`${OFFICE_API_PREFIX}/business-lines`, {
    method: 'POST',
    body: payload,
  });
}

export async function updateBusinessLine(
  id: string,
  payload: UpdateBusinessLinePayload,
): Promise<BusinessLineResponse> {
  return apiRequest<BusinessLineResponse>(`${OFFICE_API_PREFIX}/business-lines/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: payload,
  });
}

export async function transitionBusinessLineState(
  id: string,
  state: BusinessLineState,
): Promise<BusinessLineResponse> {
  return apiRequest<BusinessLineResponse>(
    `${OFFICE_API_PREFIX}/business-lines/${encodeURIComponent(id)}/state`,
    {
      method: 'PATCH',
      body: { state },
    },
  );
}
