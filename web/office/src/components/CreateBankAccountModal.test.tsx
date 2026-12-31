import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as authApi from '../api/auth';
import { ApiError } from '../api/client';
import * as customersApi from '../api/customers';
import type { BankAccount } from '../api/customers';
import { AuthProvider } from '../auth/AuthProvider';
import { BankAccountModal } from './CreateBankAccountModal';

vi.mock('../api/auth', () => ({
  getMe: vi.fn(),
  requestLink: vi.fn(),
  verifyLink: vi.fn(),
  logout: vi.fn(),
}));

vi.mock('../api/customers', () => ({
  createBankAccount: vi.fn(),
  updateBankAccount: vi.fn(),
}));

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedCreateBankAccount = vi.mocked(customersApi.createBankAccount);
const mockedUpdateBankAccount = vi.mocked(customersApi.updateBankAccount);

function makeAccount(overrides: Partial<BankAccount> = {}): BankAccount {
  return {
    id: 'ba-1',
    customer_id: 'c-1',
    label: 'Main account',
    bank_name: 'Test Bank',
    bank_identifier: '',
    account_number: '1234567890',
    iban: '',
    correspondent_account: '',
    currency_code: 'USD',
    state: 'active',
    valid_from: '2026-12-28T12:00:00Z',
    valid_to: null,
    created_at: '2026-12-28T12:00:00Z',
    updated_at: '2026-12-28T12:00:00Z',
    ...overrides,
  };
}

function renderModal({ account, onConflict }: { account?: BankAccount; onConflict?: (message: string) => void } = {}) {
  const onClose = vi.fn();
  const onSaved = vi.fn();
  render(
    <MemoryRouter>
      <AuthProvider>
        <BankAccountModal
          open
          customerId="c-1"
          account={account}
          onClose={onClose}
          onSaved={onSaved}
          onConflict={onConflict ?? (() => {})}
        />
      </AuthProvider>
    </MemoryRouter>,
  );
  return { onClose, onSaved };
}

describe('BankAccountModal', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
  });

  it('submits the create payload and notifies the parent', async () => {
    mockedCreateBankAccount.mockResolvedValue({
      bank_account: makeAccount({ id: 'ba-new', label: 'New account' }),
    });
    const user = userEvent.setup();
    const { onClose, onSaved } = renderModal();

    await user.type(await screen.findByLabelText('Label'), ' New account ');
    await user.type(screen.getByLabelText('Bank name'), 'New Bank');
    await user.type(screen.getByLabelText('Account number'), '987654');
    await user.type(screen.getByLabelText('Currency code'), 'usd');
    await user.click(screen.getByRole('button', { name: 'Add' }));

    await waitFor(() =>
      expect(mockedCreateBankAccount).toHaveBeenCalledWith('c-1', {
        label: 'New account',
        bank_name: 'New Bank',
        bank_identifier: '',
        account_number: '987654',
        iban: '',
        correspondent_account: '',
        currency_code: 'USD',
      }),
    );
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onSaved).toHaveBeenCalledTimes(1);
  });

  it('submits the edit payload with the expected version', async () => {
    mockedUpdateBankAccount.mockResolvedValue({
      bank_account: makeAccount({ label: 'Updated account' }),
    });
    const user = userEvent.setup();
    const { onClose, onSaved } = renderModal({ account: makeAccount() });

    await user.clear(await screen.findByLabelText('Label'));
    await user.type(screen.getByLabelText('Label'), 'Updated account');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() =>
      expect(mockedUpdateBankAccount).toHaveBeenCalledWith('c-1', 'ba-1', {
        label: 'Updated account',
        bank_name: 'Test Bank',
        bank_identifier: '',
        account_number: '1234567890',
        iban: '',
        correspondent_account: '',
        currency_code: 'USD',
        expected_updated_at: '2026-12-28T12:00:00Z',
      }),
    );
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onSaved).toHaveBeenCalledTimes(1);
  });

  it('explains the archived error on create without closing the modal', async () => {
    mockedCreateBankAccount.mockRejectedValue(new ApiError(409, 'archived'));
    const user = userEvent.setup();
    const { onClose } = renderModal();

    await user.type(await screen.findByLabelText('Bank name'), 'New Bank');
    await user.type(screen.getByLabelText('Account number'), '987654');
    await user.type(screen.getByLabelText('Currency code'), 'USD');
    await user.click(screen.getByRole('button', { name: 'Add' }));

    expect(
      await screen.findByText('The customer is archived. Restore the customer to edit bank accounts.'),
    ).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
    expect(mockedCreateBankAccount).toHaveBeenCalledTimes(1);
  });

  it('explains the archived error on edit without closing the modal', async () => {
    mockedUpdateBankAccount.mockRejectedValue(new ApiError(409, 'archived'));
    const user = userEvent.setup();
    const { onClose } = renderModal({ account: makeAccount() });

    await user.click(await screen.findByRole('button', { name: 'Save' }));

    expect(
      await screen.findByText('The customer is archived. Restore the customer to edit bank accounts.'),
    ).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
  });
});
