import { afterEach, describe, expect, it, vi } from 'vitest';

import { listAuditEntries } from './audit';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('audit API', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('lists audit entries with pagination query parameters', async () => {
    const payload = { entries: [], total: 0, limit: 50, offset: 100 };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload));
    vi.stubGlobal('fetch', fetchMock);

    await expect(listAuditEntries({ limit: 50, offset: 100 })).resolves.toEqual(payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/audit?limit=50&offset=100');
    expect(init.method).toBe('GET');
  });

  it('lists all audit entries when no pagination is given', async () => {
    const payload = { entries: [], total: 0, limit: 20, offset: 0 };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload));
    vi.stubGlobal('fetch', fetchMock);

    await listAuditEntries();

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/audit');
    expect(init.method).toBe('GET');
  });
});
