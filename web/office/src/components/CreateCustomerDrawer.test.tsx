import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as authApi from '../api/auth';
import { ApiError } from '../api/client';
import * as customersApi from '../api/customers';
import type { Customer } from '../api/customers';
import { AuthProvider } from '../auth/AuthProvider';
import { CreateCustomerDrawer } from './CreateCustomerDrawer';

vi.mock('../api/auth', () => ({
  getMe: vi.fn(),
  requestLink: vi.fn(),
  verifyLink: vi.fn(),
  logout: vi.fn(),
}));

vi.mock('../api/customers', () => ({
  createCustomer: vi.fn(),
}));

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedCreateCustomer = vi.mocked(customersApi.createCustomer);

const companyCustomer: Customer = {
  id: 'c-1',
  business_line_id: 'bl-1',
  kind: 'company',
  name: 'Acme LLC',
  email: 'billing@acme.test',
  tax_id: '',
  state: 'active',
  created_at: '2026-12-28T12:00:00Z',
  updated_at: '2026-12-28T12:00:00Z',
};

function renderDrawer() {
  const onClose = vi.fn();
  const onCreated = vi.fn();
  render(
    <MemoryRouter>
      <AuthProvider>
        <CreateCustomerDrawer
          open
          businessLineId="bl-1"
          onClose={onClose}
          onCreated={onCreated}
        />
      </AuthProvider>
    </MemoryRouter>,
  );
  return { onClose, onCreated };
}

describe('CreateCustomerDrawer', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
  });

  it('switches conditional fields between company and individual', async () => {
    const user = userEvent.setup();
    renderDrawer();

    expect(screen.getByLabelText('Legal name')).toBeInTheDocument();
    expect(screen.queryByLabelText('First name')).not.toBeInTheDocument();

    await user.click(screen.getByText('Individual'));

    expect(await screen.findByLabelText('First name')).toBeInTheDocument();
    expect(screen.queryByLabelText('Legal name')).not.toBeInTheDocument();
  });

  it('validates required fields before submitting', async () => {
    const user = userEvent.setup();
    renderDrawer();

    await user.click(screen.getByRole('button', { name: 'Create' }));

    expect(await screen.findByText('Enter a legal name.')).toBeInTheDocument();
    expect(mockedCreateCustomer).not.toHaveBeenCalled();
  });

  it('submits the company payload and notifies the parent', async () => {
    mockedCreateCustomer.mockResolvedValue({ customer: companyCustomer });
    const user = userEvent.setup();
    const { onClose, onCreated } = renderDrawer();

    await user.type(screen.getByLabelText('Name'), '  Acme  ');
    await user.type(screen.getByLabelText('Email'), 'billing@acme.test');
    await user.type(screen.getByLabelText('Tax ID'), '123456');
    await user.type(screen.getByLabelText('Legal name'), '  Acme LLC  ');
    await user.type(screen.getByLabelText('Country code'), 'us');
    await user.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() =>
      expect(mockedCreateCustomer).toHaveBeenCalledWith({
        business_line_id: 'bl-1',
        kind: 'company',
        name: 'Acme',
        email: 'billing@acme.test',
        tax_id: '123456',
        company: {
          legal_name: 'Acme LLC',
          legal_name_short: '',
          registration_number: '',
          country_code: 'US',
        },
      }),
    );
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onCreated).toHaveBeenCalledTimes(1);
  });

  it('submits individual details with a nullable birth date', async () => {
    mockedCreateCustomer.mockResolvedValue({
      customer: { ...companyCustomer, kind: 'individual', name: 'Jane Doe' },
    });
    const user = userEvent.setup();
    renderDrawer();

    await user.click(screen.getByText('Individual'));
    await user.type(await screen.findByLabelText('First name'), ' Jane ');
    await user.type(screen.getByLabelText('Last name'), ' Doe ');
    fireEvent.change(screen.getByLabelText('Birth date'), { target: { value: '1990-01-31' } });
    await user.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() =>
      expect(mockedCreateCustomer).toHaveBeenCalledWith({
        business_line_id: 'bl-1',
        kind: 'individual',
        name: '',
        email: '',
        tax_id: '',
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
    mockedCreateCustomer.mockRejectedValue(new ApiError(409, 'email_taken'));
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText('Email'), 'taken@acme.test');
    await user.type(screen.getByLabelText('Legal name'), 'Acme LLC');
    await user.click(screen.getByRole('button', { name: 'Create' }));

    expect(
      await screen.findByText('This email is already used by another customer.'),
    ).toBeInTheDocument();
  });

  it('shows form-level errors for invalid names', async () => {
    mockedCreateCustomer.mockRejectedValue(new ApiError(422, 'invalid_name'));
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText('Legal name'), 'Acme LLC');
    await user.click(screen.getByRole('button', { name: 'Create' }));

    expect(await screen.findByText('Enter valid customer name details.')).toBeInTheDocument();
  });
});
