import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError, apiRequest, setUnauthorizedHandler } from './client';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('apiRequest', () => {
  afterEach(() => {
    setUnauthorizedHandler(null);
    vi.unstubAllGlobals();
  });

  it('sends credentials same-origin and CSRF header for mutations', async () => {
    document.cookie = '__Host-csrf=host-token; Secure; Path=/';
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ user: { id: '1', email: 'user@example.com' } }));
    vi.stubGlobal('fetch', fetchMock);

    await apiRequest('/api/auth/verify-link', { method: 'POST', body: { token: 'abc' } });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/auth/verify-link');
    expect(init.credentials).toBe('same-origin');
    expect(init.method).toBe('POST');
    expect(init.body).toBe(JSON.stringify({ token: 'abc' }));
    expect(init.headers).toMatchObject({
      Accept: 'application/json',
      'Content-Type': 'application/json',
      'X-CSRF-Token': 'host-token',
    });
  });

  it('does not send CSRF header for GET requests', async () => {
    document.cookie = 'csrf=plain-token';
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ user: { id: '1', email: 'user@example.com' } }));
    vi.stubGlobal('fetch', fetchMock);

    await apiRequest('/api/auth/me');

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(init.credentials).toBe('same-origin');
    expect(init.headers).not.toHaveProperty('X-CSRF-Token');
  });

  it('returns undefined for 204 responses', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(apiRequest('/api/auth/logout', { method: 'POST' })).resolves.toBeUndefined();
  });

  it('throws ApiError with the server error code', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ error: 'invalid_link' }, 400));
    vi.stubGlobal('fetch', fetchMock);

    await expect(apiRequest('/api/auth/verify-link', { method: 'POST', body: { token: 'bad' } })).rejects.toMatchObject({
      name: 'ApiError',
      status: 400,
      code: 'invalid_link',
    });
  });

  it('throws ApiError for non-json failures', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('upstream failed', { status: 502 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(apiRequest('/api/auth/me')).rejects.toEqual(new ApiError(502, 'request_failed'));
  });

  it('retries once with a fresh CSRF token after refreshing via /api/auth/me on invalid_csrf', async () => {
    document.cookie = '__Host-csrf=stale-token; Secure; Path=/';
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: 'invalid_csrf' }, 403))
      .mockImplementationOnce(async () => {
        document.cookie = '__Host-csrf=fresh-token; Secure; Path=/';
        return jsonResponse({ user: { id: '1', email: 'user@example.com' } });
      })
      .mockResolvedValueOnce(jsonResponse({ customer: { id: '1' } }));
    vi.stubGlobal('fetch', fetchMock);

    const result = await apiRequest('/api/office/customers/1', { method: 'PATCH', body: { name: 'x' } });

    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[1]?.[0]).toBe('/api/auth/me');
    const retryInit = fetchMock.mock.calls[2]?.[1] as RequestInit;
    expect(retryInit.headers).toMatchObject({ 'X-CSRF-Token': 'fresh-token' });
    expect(result).toEqual({ customer: { id: '1' } });
  });

  it('does not retry the original request when the CSRF refresh fails', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ error: 'invalid_csrf' }, 403));
    vi.stubGlobal('fetch', fetchMock);

    await expect(apiRequest('/api/office/customers/1', { method: 'POST', body: {} })).rejects.toEqual(
      new ApiError(403, 'invalid_csrf'),
    );
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('does not retry on 403 responses other than invalid_csrf', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ error: 'forbidden' }, 403));
    vi.stubGlobal('fetch', fetchMock);

    await expect(apiRequest('/api/office/customers/1', { method: 'PATCH', body: {} })).rejects.toEqual(
      new ApiError(403, 'forbidden'),
    );
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('notifies the unauthorized handler on 401 responses', async () => {
    const handler = vi.fn();
    setUnauthorizedHandler(handler);
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ error: 'unauthorized' }, 401));
    vi.stubGlobal('fetch', fetchMock);

    await expect(apiRequest('/api/office/customers')).rejects.toEqual(new ApiError(401, 'unauthorized'));
    expect(handler).toHaveBeenCalledTimes(1);
  });

  it('does not notify the unauthorized handler for other errors', async () => {
    const handler = vi.fn();
    setUnauthorizedHandler(handler);
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ error: 'forbidden' }, 403));
    vi.stubGlobal('fetch', fetchMock);

    await expect(apiRequest('/api/office/customers')).rejects.toEqual(new ApiError(403, 'forbidden'));
    expect(handler).not.toHaveBeenCalled();
  });
});
