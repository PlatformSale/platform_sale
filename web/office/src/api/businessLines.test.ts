import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  createBusinessLine,
  listBusinessLines,
  transitionBusinessLineState,
  updateBusinessLine,
} from './businessLines';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const line = {
  id: 'bl-1',
  name: 'Main',
  state: 'active',
  created_at: '2026-12-28T12:00:00Z',
  updated_at: '2026-12-28T12:00:00Z',
};

describe('businessLines API', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('lists business lines with a GET request', async () => {
    const payload = { business_lines: [line] };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload));
    vi.stubGlobal('fetch', fetchMock);

    await expect(listBusinessLines()).resolves.toEqual(payload);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/business-lines');
    expect(init.method).toBe('GET');
    expect(init.credentials).toBe('same-origin');
  });

  it('creates a business line with a POST request', async () => {
    const payload = { business_line: line };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload, 201));
    vi.stubGlobal('fetch', fetchMock);

    await expect(createBusinessLine({ name: 'Main' })).resolves.toEqual(payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/business-lines');
    expect(init.method).toBe('POST');
    expect(JSON.parse(init.body as string)).toEqual({ name: 'Main' });
  });

  it('updates a business line name with a PATCH request', async () => {
    const payload = { business_line: { ...line, name: 'Retail' } };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload));
    vi.stubGlobal('fetch', fetchMock);

    await expect(
      updateBusinessLine('bl-1', { name: 'Retail', expected_updated_at: line.updated_at }),
    ).resolves.toEqual(payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/business-lines/bl-1');
    expect(init.method).toBe('PATCH');
    expect(JSON.parse(init.body as string)).toEqual({
      name: 'Retail',
      expected_updated_at: line.updated_at,
    });
  });

  it('transitions a business line state with a PATCH request', async () => {
    const payload = { business_line: { ...line, state: 'archived' } };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload));
    vi.stubGlobal('fetch', fetchMock);

    await expect(transitionBusinessLineState('bl-1', 'archived')).resolves.toEqual(payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/business-lines/bl-1/state');
    expect(init.method).toBe('PATCH');
    expect(JSON.parse(init.body as string)).toEqual({ state: 'archived' });
  });
});
