import { afterEach, describe, expect, it, vi } from 'vitest';

import { logout } from './auth';
import { ApiError } from './client';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('logout', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('retries once after refreshing CSRF via /api/auth/me on 403', async () => {
    document.cookie = '__Host-csrf=fresh-token; Secure; Path=/';
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: 'invalid_csrf' }, 403))
      .mockResolvedValueOnce(jsonResponse({ user: { id: '1', email: 'user@example.com' } }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);

    await logout();

    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[0]?.[0]).toBe('/api/auth/logout');
    expect(fetchMock.mock.calls[1]?.[0]).toBe('/api/auth/me');
    expect(fetchMock.mock.calls[2]?.[0]).toBe('/api/auth/logout');
    const retryInit = fetchMock.mock.calls[2]?.[1] as RequestInit;
    expect(retryInit.headers).toMatchObject({ 'X-CSRF-Token': 'fresh-token' });
  });

  it('does not retry on 500', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ error: 'internal_error' }, 500));
    vi.stubGlobal('fetch', fetchMock);

    await expect(logout()).rejects.toEqual(new ApiError(500, 'internal_error'));
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
