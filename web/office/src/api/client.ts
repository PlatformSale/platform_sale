import { getCSRFToken } from '../lib/csrf';

const CSRF_RETRY_STATUS = 403;
const CSRF_RETRY_CODE = 'invalid_csrf';
const UNAUTHORIZED_STATUS = 401;

let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string) {
    super(`API request failed with status ${status}: ${code}`);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  body?: unknown;
  headers?: Record<string, string>;
}

async function requestOnce<T = unknown>(path: string, options: RequestOptions): Promise<T> {
  const method = options.method ?? 'GET';
  const hasBody = options.body !== undefined;
  const headers: Record<string, string> = {
    Accept: 'application/json',
  };

  if (hasBody) {
    headers['Content-Type'] = 'application/json';
  }

  if (method !== 'GET') {
    const csrfToken = getCSRFToken();
    if (csrfToken) {
      headers['X-CSRF-Token'] = csrfToken;
    }
  }

  const init: RequestInit = {
    method,
    credentials: 'same-origin',
    headers: { ...headers, ...options.headers },
  };

  if (hasBody) {
    init.body = JSON.stringify(options.body);
  }

  const response = await fetch(path, init);

  if (response.status === 204) {
    return undefined as T;
  }

  const text = await response.text();
  let payload: unknown;
  if (text !== '') {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = undefined;
    }
  }

  if (!response.ok) {
    let code = 'request_failed';
    if (typeof payload === 'object' && payload !== null && 'error' in payload) {
      const error = (payload as { error?: unknown }).error;
      if (typeof error === 'string' && error !== '') {
        code = error;
      }
    }

    const error = new ApiError(response.status, code);
    if (response.status === UNAUTHORIZED_STATUS) {
      unauthorizedHandler?.();
    }
    throw error;
  }

  return payload as T;
}

async function refreshCSRFToken(): Promise<void> {
  const auth = await import('./auth');
  await auth.getMe();
}

export async function apiRequest<T = unknown>(path: string, options: RequestOptions = {}): Promise<T> {
  try {
    return await requestOnce<T>(path, options);
  } catch (error) {
    const method = options.method ?? 'GET';
    if (
      method === 'GET' ||
      !(error instanceof ApiError) ||
      error.status !== CSRF_RETRY_STATUS ||
      error.code !== CSRF_RETRY_CODE
    ) {
      throw error;
    }

    await refreshCSRFToken();
    return requestOnce<T>(path, options);
  }
}
