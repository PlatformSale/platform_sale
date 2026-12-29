import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  closeBankAccount,
  createBankAccount,
  createCustomer,
  getCustomer,
  listBankAccounts,
  listCustomers,
  transitionCustomerState,
  updateBankAccount,
} from './customers';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('customers API', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('lists customers with query parameters', async () => {
    const payload = { customers: [], total: 0, limit: 50, offset: 100 };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(payload));
    vi.stubGlobal('fetch', fetchMock);

    await expect(listCustomers({ businessLineId: 'bl-1', limit: 50, offset: 100 })).resolves.toEqual(payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/customers?business_line_id=bl-1&limit=50&offset=100');
    expect(init.method).toBe('GET');
  });

  it('creates a customer with a JSON body', async () => {
    const payload = {
      business_line_id: 'bl-1',
      kind: 'company' as const,
      name: '',
      email: 'billing@acme.test',
      tax_id: '',
      company: {
        legal_name: 'Acme LLC',
        legal_name_short: '',
        registration_number: '',
        country_code: 'US',
      },
    };
    const response = { customer: { id: 'c-1' } };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(response, 201));
    vi.stubGlobal('fetch', fetchMock);

    await expect(createCustomer(payload)).resolves.toEqual(response);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/customers');
    expect(init.method).toBe('POST');
    expect(init.body).toBe(JSON.stringify(payload));
  });

  it('gets a customer by id', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ customer: { id: 'c-1' } }));
    vi.stubGlobal('fetch', fetchMock);

    await getCustomer('c-1');

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/customers/c-1');
    expect(init.method).toBe('GET');
  });

  it('patches the customer state', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ customer: { id: 'c-1', state: 'archived' } }));
    vi.stubGlobal('fetch', fetchMock);

    await transitionCustomerState('c-1', 'archived');

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/customers/c-1/state');
    expect(init.method).toBe('PATCH');
    expect(init.body).toBe(JSON.stringify({ state: 'archived' }));
  });

  it('lists bank accounts', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ bank_accounts: [] }));
    vi.stubGlobal('fetch', fetchMock);

    await listBankAccounts('c-1');

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/customers/c-1/bank-accounts');
    expect(init.method).toBe('GET');
  });

  it('creates a bank account', async () => {
    const payload = {
      label: '',
      bank_name: 'Test Bank',
      bank_identifier: '',
      account_number: '1234567890',
      iban: '',
      correspondent_account: '',
      currency_code: 'USD',
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ bank_account: { id: 'ba-1' } }, 201));
    vi.stubGlobal('fetch', fetchMock);

    await createBankAccount('c-1', payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/customers/c-1/bank-accounts');
    expect(init.method).toBe('POST');
    expect(init.body).toBe(JSON.stringify(payload));
  });

  it('updates a bank account', async () => {
    const payload = {
      label: 'Updated',
      expected_updated_at: '2026-12-28T12:00:00Z',
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ bank_account: { id: 'ba-1', label: 'Updated' } }));
    vi.stubGlobal('fetch', fetchMock);

    await updateBankAccount('c-1', 'ba-1', payload);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/customers/c-1/bank-accounts/ba-1');
    expect(init.method).toBe('PATCH');
    expect(init.body).toBe(JSON.stringify(payload));
  });

  it('closes a bank account', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ bank_account: { id: 'ba-1', state: 'closed' } }));
    vi.stubGlobal('fetch', fetchMock);

    await closeBankAccount('c-1', 'ba-1');

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/office/customers/c-1/bank-accounts/ba-1/close');
    expect(init.method).toBe('POST');
    expect(init.body).toBeUndefined();
  });
});
