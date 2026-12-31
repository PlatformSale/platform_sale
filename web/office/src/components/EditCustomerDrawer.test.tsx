import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as authApi from '../api/auth';
import { ApiError } from '../api/client';
import * as customersApi from '../api/customers';
import type { Customer } from '../api/customers';
import { AuthProvider } from '../auth/AuthProvider';
import { EditCustomerDrawer } from './EditCustomerDrawer';

vi.mock('../api/auth', () => ({
  getMe: vi.fn(),
  requestLink: vi.fn(),
  verifyLink: vi.fn(),
  logout: vi.fn(),
}));

vi.mock('../api/customers', () => ({
  updateCustomer: vi.fn(),
}));

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedUpdateCustomer = vi.mocked(customersApi.updateCustomer);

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

function renderDrawer(customer: Customer) {
  const onClose = vi.fn();
  const onUpdated = vi.fn();
  render(
    <MemoryRouter>
      <AuthProvider>
        <EditCustomerDrawer open customer={customer} onClose={onClose} onUpdated={onUpdated} />
      </AuthProvider>
    </MemoryRouter>,
  );
  return { onClose, onUpdated };
}

describe('EditCustomerDrawer', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
  });

  it('pre-fills the form with the company customer values and keeps the kind fixed', async () => {
    renderDrawer(companyCustomer);

    expect((await screen.findByLabelText('Name') as HTMLInputElement).value).toBe('Acme LLC');
    expect((screen.getByLabelText('Email') as HTMLInputElement).value).toBe('billing@acme.test');
    expect((screen.getByLabelText('Legal name') as HTMLInputElement).value).toBe('Acme LLC');
    expect(screen.getByRole('radio', { name: 'Company' })).toBeChecked();
    expect(screen.queryByLabelText('First name')).not.toBeInTheDocument();
  });

  it('pre-fills individual details', async () => {
    renderDrawer(individualCustomer);

    expect((await screen.findByLabelText('First name') as HTMLInputElement).value).toBe('Jane');
    expect((screen.getByLabelText('Birth date') as HTMLInputElement).value).toBe('1990-01-31');
    expect(screen.queryByLabelText('Legal name')).not.toBeInTheDocument();
  });

  it('submits the company update payload and notifies the parent', async () => {
    mockedUpdateCustomer.mockResolvedValue({ customer: companyCustomer });
    const user = userEvent.setup();
    const { onClose, onUpdated } = renderDrawer(companyCustomer);

    await user.clear(await screen.findByLabelText('Email'));
    await user.type(screen.getByLabelText('Email'), 'new@acme.test');
    await user.clear(screen.getByLabelText('Country code'));
    await user.type(screen.getByLabelText('Country code'), 'us');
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
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onUpdated).toHaveBeenCalledWith(companyCustomer);
  });

  it('submits individual details with a nullable birth date', async () => {
    mockedUpdateCustomer.mockResolvedValue({ customer: individualCustomer });
    const user = userEvent.setup();
    renderDrawer(individualCustomer);

    await user.type(await screen.findByLabelText('Last name'), '  ');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() =>
      expect(mockedUpdateCustomer).toHaveBeenCalledWith('c-2', {
        name: 'Jane Doe',
        email: '',
        tax_id: '',
        expected_updated_at: '2026-12-28T12:00:00Z',
        individual: {
          first_name: 'Jane',
          last_name: 'Doe',
          middle_name: '',
          birth_date: '1990-01-31',
        },
      }),
    );
  });

  it('maps duplicate email errors to the email field', async () => {
    mockedUpdateCustomer.mockRejectedValue(new ApiError(409, 'email_taken'));
    const user = userEvent.setup();
    renderDrawer(companyCustomer);

    await user.clear(await screen.findByLabelText('Email'));
    await user.type(screen.getByLabelText('Email'), 'taken@acme.test');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    expect(
      await screen.findByText('This email is already used by another customer.'),
    ).toBeInTheDocument();
  });

  it('reloads the customer on conflict', async () => {
    mockedUpdateCustomer.mockRejectedValue(new ApiError(409, 'conflict'));
    const user = userEvent.setup();
    const { onClose, onUpdated } = renderDrawer(companyCustomer);

    await user.click(await screen.findByRole('button', { name: 'Save' }));

    expect(
      await screen.findByText('The customer was changed by another user. The latest data has been loaded.'),
    ).toBeInTheDocument();
    expect(onUpdated).toHaveBeenCalledTimes(1);
    expect(onUpdated).toHaveBeenCalledWith();
    expect(onClose).not.toHaveBeenCalled();
  });

  it('explains that an archived customer must be restored', async () => {
    mockedUpdateCustomer.mockRejectedValue(new ApiError(409, 'archived'));
    const user = userEvent.setup();
    renderDrawer({ ...companyCustomer, state: 'archived' });

    await user.click(await screen.findByRole('button', { name: 'Save' }));

    expect(await screen.findByText('Restore the customer to edit it.')).toBeInTheDocument();
  });

  it('shows a form-level error for invalid names', async () => {
    mockedUpdateCustomer.mockRejectedValue(new ApiError(422, 'invalid_name'));
    const user = userEvent.setup();
    renderDrawer(companyCustomer);

    await user.click(screen.getByRole('button', { name: 'Save' }));

    expect(await screen.findByText('Enter valid customer name details.')).toBeInTheDocument();
  });
});
