import { afterEach, describe, expect, it, vi } from 'vitest';

import { createAPIKey, listAPIKeys, revokeAPIKey } from './apiKeys';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const apiKey = {
  id: 'key-1',
  name: 'CI key',
  key_id: '0123456789abcdef',
  key_prefix: 'ps_live_0123456789abcdef',
  scopes: ['customers:read'],
  state: 'active',
  created_by_user_id: 'user-1',
  created_at: '2026-12-28T12:00:00Z',
  expires_at: null,
  revoked_at: null,
  last_used_at: null,
  business_line_id: null,
};

describe('apiKeys API', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('lists api keys with available scopes', async () => {
    const payload = { api_keys: [apiKey], available_scopes: ['customers:read', 'customers:write'] };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload));
    vi.stubGlobal('fetch', fetchMock);

    await expect(listAPIKeys()).resolves.toEqual(payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/api-keys');
    expect(init.method).toBe('GET');
    expect(init.credentials).toBe('same-origin');
  });

  it('creates an api key with a POST request', async () => {
    const payload = {
      api_key: { ...apiKey, business_line_id: 'bl-1' },
      secret: 'ps_live_0123456789abcdef_secret',
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload, 201));
    vi.stubGlobal('fetch', fetchMock);

    await expect(
      createAPIKey({
        name: 'CI key',
        scopes: ['customers:read'],
        expires_at: '2027-01-01T00:00:00Z',
        business_line_id: 'bl-1',
      }),
    ).resolves.toEqual(payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/api-keys');
    expect(init.method).toBe('POST');
    expect(JSON.parse(init.body as string)).toEqual({
      name: 'CI key',
      scopes: ['customers:read'],
      expires_at: '2027-01-01T00:00:00Z',
      business_line_id: 'bl-1',
    });
  });

  it('revokes an api key with a POST request', async () => {
    const payload = { api_key: { ...apiKey, state: 'revoked', revoked_at: '2026-12-29T12:00:00Z' } };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload));
    vi.stubGlobal('fetch', fetchMock);

    await expect(revokeAPIKey('key-1')).resolves.toEqual(payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/api-keys/key-1/revoke');
    expect(init.method).toBe('POST');
  });
});
