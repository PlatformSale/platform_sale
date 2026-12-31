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
  updateCustomer: vi.fn(),
  transitionCustomerState: vi.fn(),
  listBankAccounts: vi.fn(),
  createBankAccount: vi.fn(),
  updateBankAccount: vi.fn(),
  closeBankAccount: vi.fn(),
}));

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedListBusinessLines = vi.mocked(businessLinesApi.listBusinessLines);
const mockedGetCustomer = vi.mocked(customersApi.getCustomer);
const mockedUpdateCustomer = vi.mocked(customersApi.updateCustomer);
const mockedTransitionCustomerState = vi.mocked(customersApi.transitionCustomerState);
const mockedListBankAccounts = vi.mocked(customersApi.listBankAccounts);

const companyCustomer: Customer = {
  id: 'c-1',
  business_line_id: 'bl-1',
  kind: 'company',
  name: 'Acme LLC',
  email: 'billing@acme.test',
  tax_id: '7701234567',
  state: 'active',
  created_at: '2026-12-28T12:00:00Z',
  updated_at: '2026-12-28T12:00:00Z',
  company: {
    legal_name: 'Acme LLC',
    legal_name_short: 'Acme',
    registration_number: 'REG-1',
    country_code: 'US',
  },
};

const individualCustomer: Customer = {
  id: 'c-2',
  business_line_id: 'bl-1',
  kind: 'individual',
  name: 'Jane Doe',
  email: '',
  tax_id: '',
  state: 'active',
  created_at: '2026-12-28T12:00:00Z',
  updated_at: '2026-12-28T12:00:00Z',
  individual: {
    first_name: 'Jane',
    last_name: 'Doe',
    middle_name: '',
    birth_date: '1990-01-31',
  },
};

function renderCustomer(customerId = 'c-1') {
  return render(
    <MemoryRouter initialEntries={[`/customers/${customerId}`]}>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </MemoryRouter>,
  );
}

async function confirmPopconfirm(user: ReturnType<typeof userEvent.setup>, label: string) {
  const buttons = screen.getAllByRole('button', { name: label });
  await user.click(buttons[buttons.length - 1]);
}

describe('CustomerPage', () => {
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
      ],
    });
    mockedListBankAccounts.mockResolvedValue({ bank_accounts: [] });
  });

  it('renders company details', async () => {
    mockedGetCustomer.mockResolvedValue({ customer: companyCustomer });
    renderCustomer();

    expect(await screen.findByRole('heading', { name: 'Acme LLC' })).toBeInTheDocument();
    expect(screen.getByText('Company details')).toBeInTheDocument();
    expect(screen.getByText('REG-1')).toBeInTheDocument();
    expect(screen.getByText('7701234567')).toBeInTheDocument();
    expect(screen.getAllByText('Main business').length).toBeGreaterThanOrEqual(2);
  });

  it('renders individual details', async () => {
    mockedGetCustomer.mockResolvedValue({ customer: individualCustomer });
    renderCustomer('c-2');

    expect(await screen.findByRole('heading', { name: 'Jane Doe' })).toBeInTheDocument();
    expect(screen.getByText('Individual details')).toBeInTheDocument();
    expect(screen.getByText('Jane')).toBeInTheDocument();
    expect(screen.getByText('Doe')).toBeInTheDocument();
    expect(screen.getByText('1990-01-31')).toBeInTheDocument();
  });

  it('archives and restores the customer', async () => {
    mockedGetCustomer.mockResolvedValue({ customer: companyCustomer });
    mockedTransitionCustomerState.mockResolvedValue({
      customer: { ...companyCustomer, state: 'archived' },
    });
    const user = userEvent.setup();
    renderCustomer();

    await screen.findByRole('heading', { name: 'Acme LLC' });
    await user.click(screen.getByRole('button', { name: 'Archive' }));
    await screen.findByText('Archive this customer?');
    await confirmPopconfirm(user, 'Archive');

    await waitFor(() =>
      expect(mockedTransitionCustomerState).toHaveBeenCalledWith('c-1', 'archived'),
    );
    expect(await screen.findByRole('button', { name: 'Restore' })).toBeInTheDocument();
    expect(screen.getByText('Archived')).toBeInTheDocument();

    mockedTransitionCustomerState.mockResolvedValue({
      customer: { ...companyCustomer, state: 'active' },
    });
    await user.click(screen.getByRole('button', { name: 'Restore' }));
    await screen.findByText('Restore this customer?');
    await confirmPopconfirm(user, 'Restore');

    await waitFor(() => expect(mockedTransitionCustomerState).toHaveBeenCalledWith('c-1', 'active'));
    expect(await screen.findByText('Active')).toBeInTheDocument();
  });

  it('disables editing for an archived customer', async () => {
    mockedGetCustomer.mockResolvedValue({ customer: { ...companyCustomer, state: 'archived' } });
    const user = userEvent.setup();
    renderCustomer();

    await screen.findByRole('heading', { name: 'Acme LLC' });
    expect(screen.getByRole('button', { name: 'Edit' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Restore' })).toBeEnabled();
    expect(
      screen.getByText('This customer is archived and read-only. Restore the customer to edit it.'),
    ).toBeInTheDocument();

    await user.hover(screen.getByRole('button', { name: 'Edit' }));
    expect(await screen.findByText('Restore the customer to edit it')).toBeInTheDocument();
  });

  it('reloads the customer after a state conflict', async () => {
    mockedGetCustomer
      .mockResolvedValueOnce({ customer: companyCustomer })
      .mockResolvedValueOnce({ customer: { ...companyCustomer, state: 'archived' } });
    mockedTransitionCustomerState.mockRejectedValue(new ApiError(409, 'state_conflict'));
    const user = userEvent.setup();
    renderCustomer();

    await screen.findByRole('heading', { name: 'Acme LLC' });
    await user.click(screen.getByRole('button', { name: 'Archive' }));
    await screen.findByText('Archive this customer?');
    await confirmPopconfirm(user, 'Archive');

    expect(
      await screen.findByText('The customer state changed. The customer has been reloaded.'),
    ).toBeInTheDocument();
    await waitFor(() => expect(mockedGetCustomer).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('Archived')).toBeInTheDocument();
  });

  it('edits the customer and applies the returned customer', async () => {
    mockedGetCustomer.mockResolvedValueOnce({ customer: companyCustomer });
    mockedUpdateCustomer.mockResolvedValue({ customer: { ...companyCustomer, email: 'new@acme.test' } });
    const user = userEvent.setup();
    renderCustomer();

    await screen.findByRole('heading', { name: 'Acme LLC' });
    await user.click(screen.getByRole('button', { name: 'Edit' }));

    const emailInput = await screen.findByLabelText('Email');
    await user.clear(emailInput);
    await user.type(emailInput, 'new@acme.test');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() =>
      expect(mockedUpdateCustomer).toHaveBeenCalledWith('c-1', {
        name: 'Acme LLC',
        email: 'new@acme.test',
        tax_id: '7701234567',
        expected_updated_at: '2026-12-28T12:00:00Z',
        company: {
          legal_name: 'Acme LLC',
          legal_name_short: 'Acme',
          registration_number: 'REG-1',
          country_code: 'US',
        },
      }),
    );
    expect(mockedGetCustomer).toHaveBeenCalledTimes(1);
    expect(await screen.findByText('new@acme.test')).toBeInTheDocument();
  });

  it('shows a not-found state for a missing customer', async () => {
    mockedGetCustomer.mockRejectedValue(new ApiError(404, 'not_found'));
    renderCustomer('missing');

    expect(await screen.findByText('Customer not found')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Back to customers' })).toBeInTheDocument();
  });
});
