import { apiRequest } from './client';
import { OFFICE_API_PREFIX } from './officePaths';

export interface BusinessLine {
  id: string;
  name: string;
  state: string;
}

export interface BusinessLineListResponse {
  business_lines: BusinessLine[];
}

export async function listBusinessLines(): Promise<BusinessLineListResponse> {
  return apiRequest<BusinessLineListResponse>(`${OFFICE_API_PREFIX}/business-lines`);
}
