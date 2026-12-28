import { afterEach, describe, expect, it, vi } from 'vitest';

import { listBusinessLines } from './businessLines';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('businessLines API', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('lists business lines with a GET request', async () => {
    const payload = { business_lines: [{ id: 'bl-1', name: 'Main', state: 'active' }] };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload));
    vi.stubGlobal('fetch', fetchMock);

    await expect(listBusinessLines()).resolves.toEqual(payload);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/business-lines');
    expect(init.method).toBe('GET');
    expect(init.credentials).toBe('same-origin');
  });
});
