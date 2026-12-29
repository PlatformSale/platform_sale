import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as authApi from '../api/auth';
import * as businessLinesApi from '../api/businessLines';
import { ApiError } from '../api/client';
import * as customersApi from '../api/customers';
import type { Customer } from '../api/customers';
import { AppRoutes } from '../App';
import { AuthProvider } from '../auth/AuthProvider';

vi.mock('../api/auth', () => ({
  getMe: vi.fn(),
  requestLink: vi.fn(),
  verifyLink: vi.fn(),
  logout: vi.fn(),
}));

vi.mock('../api/businessLines', () => ({
  listBusinessLines: vi.fn(),
  createBusinessLine: vi.fn(),
  updateBusinessLine: vi.fn(),
  transitionBusinessLineState: vi.fn(),
}));

vi.mock('../api/customers', () => ({
  listCustomers: vi.fn(),
  createCustomer: vi.fn(),
  getCustomer: vi.fn(),
  transitionCustomerState: vi.fn(),
  listBankAccounts: vi.fn(),
  createBankAccount: vi.fn(),
  updateBankAccount: vi.fn(),
  closeBankAccount: vi.fn(),
}));

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedListBusinessLines = vi.mocked(businessLinesApi.listBusinessLines);
const mockedListCustomers = vi.mocked(customersApi.listCustomers);
const mockedCreateCustomer = vi.mocked(customersApi.createCustomer);

function makeCustomer(overrides: Partial<Customer> = {}): Customer {
  return {
    id: 'c-1',
    business_line_id: 'bl-1',
    kind: 'company',
    name: 'Acme LLC',
    email: 'billing@acme.test',
    tax_id: '123456',
    state: 'active',
    created_at: '2026-12-28T12:00:00Z',
    updated_at: '2026-12-28T12:00:00Z',
    ...overrides,
  };
}

function renderApp(initialEntry: string) {
  return render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </MemoryRouter>,
  );
}

describe('CustomersPage', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
    mockedListBusinessLines.mockResolvedValue({
      business_lines: [
        {
          id: 'bl-1',
          name: 'Main business',
          state: 'active',
          created_at: '2026-12-28T12:00:00Z',
          updated_at: '2026-12-28T12:00:00Z',
        },
        {
          id: 'bl-2',
          name: 'Second business',
          state: 'active',
          created_at: '2026-12-28T12:00:00Z',
          updated_at: '2026-12-28T12:00:00Z',
        },
      ],
    });
  });

  it('loads the customer list scoped to the selected business line', async () => {
    mockedListCustomers.mockResolvedValue({
      customers: [makeCustomer()],
      total: 1,
      limit: 20,
      offset: 0,
    });

    renderApp('/customers');

    expect(await screen.findByText('Acme LLC')).toBeInTheDocument();
    expect(mockedListCustomers).toHaveBeenCalledWith({
      businessLineId: 'bl-1',
      limit: 20,
      offset: 0,
    });
  });

  it('requests the next page with the correct offset', async () => {
    mockedListCustomers.mockImplementation((params) =>
      Promise.resolve(
        params.offset === 20
          ? {
              customers: [makeCustomer({ id: 'c-2', name: 'Second customer' })],
              total: 25,
              limit: 20,
              offset: 20,
            }
          : {
              customers: [makeCustomer()],
              total: 25,
              limit: 20,
              offset: 0,
            },
      ),
    );

    const user = userEvent.setup();
    renderApp('/customers');

    await screen.findByText('Acme LLC');
    await user.click(screen.getByRole('button', { name: 'Page 2' }));

    expect(await screen.findByText('Second customer')).toBeInTheDocument();
    expect(mockedListCustomers).toHaveBeenCalledWith({
      businessLineId: 'bl-1',
      limit: 20,
      offset: 20,
    });
  });

  it('shows an error with retry and then an empty state', async () => {
    mockedListCustomers
      .mockRejectedValueOnce(new ApiError(500, 'internal_error'))
      .mockResolvedValueOnce({ customers: [], total: 0, limit: 20, offset: 0 });

    const user = userEvent.setup();
    renderApp('/customers');

    expect(
      await screen.findByText('Unable to load customers right now. Please try again.'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Retry' }));

    expect(await screen.findByText('No customers in this business line yet.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Create customer' })).toBeInTheDocument();
  });

  it('resets to page 1 when the business line changes', async () => {
    mockedListCustomers.mockImplementation((params) => {
      if (params.businessLineId === 'bl-2') {
        return Promise.resolve({
          customers: [makeCustomer({ id: 'c-3', name: 'Other line customer', business_line_id: 'bl-2' })],
          total: 1,
          limit: 20,
          offset: 0,
        });
      }

      return Promise.resolve(
        params.offset === 20
          ? {
              customers: [makeCustomer({ id: 'c-2', name: 'Second page customer' })],
              total: 25,
              limit: 20,
              offset: 20,
            }
          : {
              customers: [makeCustomer()],
              total: 25,
              limit: 20,
              offset: 0,
            },
      );
    });

    const user = userEvent.setup();
    renderApp('/customers');

    await screen.findByText('Acme LLC');
    await user.click(screen.getByRole('button', { name: 'Page 2' }));
    await screen.findByText('Second page customer');

    await user.click(screen.getByRole('combobox', { name: 'Business line' }));
    await user.click(await screen.findByTitle('Second business'));

    expect(await screen.findByText('Other line customer')).toBeInTheDocument();
    await waitFor(() =>
      expect(mockedListCustomers).toHaveBeenLastCalledWith({
        businessLineId: 'bl-2',
        limit: 20,
        offset: 0,
      }),
    );
  });

  it('opens the create customer drawer', async () => {
    mockedListCustomers.mockResolvedValue({
      customers: [makeCustomer()],
      total: 1,
      limit: 20,
      offset: 0,
    });

    const user = userEvent.setup();
    renderApp('/customers');

    await screen.findByText('Acme LLC');
    await user.click(screen.getByRole('button', { name: 'Create customer' }));

    expect(await screen.findByLabelText('Legal name')).toBeInTheDocument();
  });

  it('reloads the first page after creating a customer', async () => {
    mockedListCustomers
      .mockResolvedValueOnce({
        customers: [makeCustomer()],
        total: 1,
        limit: 20,
        offset: 0,
      })
      .mockResolvedValueOnce({
        customers: [makeCustomer(), makeCustomer({ id: 'c-2', name: 'Created customer' })],
        total: 2,
        limit: 20,
        offset: 0,
      });
    mockedCreateCustomer.mockResolvedValue({ customer: makeCustomer({ id: 'c-2', name: 'Created customer' }) });

    const user = userEvent.setup();
    renderApp('/customers');

    await screen.findByText('Acme LLC');
    await user.click(screen.getByRole('button', { name: 'Create customer' }));
    await user.type(await screen.findByLabelText('Legal name'), 'Created customer');
    await user.click(screen.getByRole('button', { name: 'Create' }));

    expect(await screen.findByText('Created customer')).toBeInTheDocument();
    expect(mockedListCustomers).toHaveBeenCalledTimes(2);
    expect(mockedListCustomers).toHaveBeenLastCalledWith({
      businessLineId: 'bl-1',
      limit: 20,
      offset: 0,
    });
  });
});
