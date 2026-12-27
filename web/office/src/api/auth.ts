import { ApiError, apiRequest } from './client';

export interface User {
  id: string;
  email: string;
}

export interface UserResponse {
  user: User;
}

export async function requestLink(email: string): Promise<void> {
  await apiRequest<void>('/api/auth/request-link', {
    method: 'POST',
    body: { email },
  });
}

export async function verifyLink(token: string): Promise<UserResponse> {
  return apiRequest<UserResponse>('/api/auth/verify-link', {
    method: 'POST',
    body: { token },
  });
}

export async function getMe(): Promise<UserResponse> {
  return apiRequest<UserResponse>('/api/auth/me');
}

export async function logout(): Promise<void> {
  try {
    await apiRequest<void>('/api/auth/logout', { method: 'POST' });
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 403) {
      throw error;
    }

    await getMe();
    await apiRequest<void>('/api/auth/logout', { method: 'POST' });
  }
}
