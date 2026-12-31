import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as authApi from '../api/auth';
import { ApiError } from '../api/client';
import * as customersApi from '../api/customers';
import type { BankAccount } from '../api/customers';
import { AuthProvider } from '../auth/AuthProvider';
import { BankAccountsSection } from './BankAccountsSection';

vi.mock('../api/auth', () => ({
  getMe: vi.fn(),
  requestLink: vi.fn(),
  verifyLink: vi.fn(),
  logout: vi.fn(),
}));

vi.mock('../api/customers', () => ({
  listBankAccounts: vi.fn(),
  createBankAccount: vi.fn(),
  updateBankAccount: vi.fn(),
  closeBankAccount: vi.fn(),
}));

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedListBankAccounts = vi.mocked(customersApi.listBankAccounts);
const mockedCreateBankAccount = vi.mocked(customersApi.createBankAccount);
const mockedUpdateBankAccount = vi.mocked(customersApi.updateBankAccount);
const mockedCloseBankAccount = vi.mocked(customersApi.closeBankAccount);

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

function renderSection({ customerArchived = false }: { customerArchived?: boolean } = {}) {
  render(
    <MemoryRouter>
      <AuthProvider>
        <BankAccountsSection customerId="c-1" customerArchived={customerArchived} />
      </AuthProvider>
    </MemoryRouter>,
  );
}

async function confirmPopconfirm(user: ReturnType<typeof userEvent.setup>, label: string) {
  const buttons = screen.getAllByRole('button', { name: label });
  await user.click(buttons[buttons.length - 1]);
}

describe('BankAccountsSection', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
  });

  it('renders accounts and offers editing and closing only for active accounts', async () => {
    mockedListBankAccounts.mockResolvedValue({
      bank_accounts: [
        makeAccount(),
        makeAccount({ id: 'ba-2', label: 'Closed account', state: 'closed', valid_to: '2026-12-29T12:00:00Z' }),
      ],
    });
    renderSection();

    expect(await screen.findByText('Main account')).toBeInTheDocument();
    expect(screen.getByText('Closed account')).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'Edit' })).toHaveLength(1);
    expect(screen.getAllByRole('button', { name: 'Close' })).toHaveLength(1);
  });

  it('adds a bank account with normalized codes and appends it to the list', async () => {
    mockedListBankAccounts.mockResolvedValue({ bank_accounts: [] });
    mockedCreateBankAccount.mockResolvedValue({
      bank_account: makeAccount({ id: 'ba-new', label: 'New account', bank_name: 'New Bank' }),
    });
    const user = userEvent.setup();
    renderSection();

    expect(await screen.findByText('No bank accounts yet.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Add account' }));

    await user.type(await screen.findByLabelText('Label'), ' New account ');
    await user.type(screen.getByLabelText('Bank name'), 'New Bank');
    await user.type(screen.getByLabelText('Bank identifier'), 'BI-1');
    await user.type(screen.getByLabelText('Account number'), '987654');
    await user.type(screen.getByLabelText('IBAN'), 'ru66 0445 2522 5400 0000 0000');
    await user.type(screen.getByLabelText('Correspondent account'), 'CORR-1');
    await user.type(screen.getByLabelText('Currency code'), 'usd');
    await user.click(screen.getByRole('button', { name: 'Add' }));

    await waitFor(() =>
      expect(mockedCreateBankAccount).toHaveBeenCalledWith('c-1', {
        label: 'New account',
        bank_name: 'New Bank',
        bank_identifier: 'BI-1',
        account_number: '987654',
        iban: 'RU66 0445 2522 5400 0000 0000',
        correspondent_account: 'CORR-1',
        currency_code: 'USD',
      }),
    );
    expect(await screen.findByText('New Bank')).toBeInTheDocument();
  });

  it('hides mutations for an archived customer', async () => {
    mockedListBankAccounts.mockResolvedValue({ bank_accounts: [makeAccount()] });
    renderSection({ customerArchived: true });

    expect(await screen.findByText('Main account')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add account' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Close' })).not.toBeInTheDocument();
  });

  it('explains the archived error on close', async () => {
    mockedListBankAccounts.mockResolvedValue({ bank_accounts: [makeAccount()] });
    mockedCloseBankAccount.mockRejectedValue(new ApiError(409, 'archived'));
    const user = userEvent.setup();
    renderSection();

    await screen.findByText('Main account');
    await user.click(screen.getByRole('button', { name: 'Close' }));
    await confirmPopconfirm(user, 'Close');

    expect(
      await screen.findByText('The customer is archived. Restore the customer to edit bank accounts.'),
    ).toBeInTheDocument();
    expect(mockedListBankAccounts).toHaveBeenCalledTimes(1);
  });

  it('explains the archived error when adding an account', async () => {
    mockedListBankAccounts.mockResolvedValue({ bank_accounts: [] });
    mockedCreateBankAccount.mockRejectedValue(new ApiError(409, 'archived'));
    const user = userEvent.setup();
    renderSection();

    expect(await screen.findByText('No bank accounts yet.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Add account' }));
    await user.type(screen.getByLabelText('Bank name'), 'New Bank');
    await user.type(screen.getByLabelText('Account number'), '987654');
    await user.type(screen.getByLabelText('Currency code'), 'usd');
    await user.click(screen.getByRole('button', { name: 'Add' }));

    expect(
      await screen.findByText('The customer is archived. Restore the customer to edit bank accounts.'),
    ).toBeInTheDocument();
  });

  it('closes an active account and updates the row', async () => {
    mockedListBankAccounts.mockResolvedValue({ bank_accounts: [makeAccount()] });
    mockedCloseBankAccount.mockResolvedValue({
      bank_account: makeAccount({ state: 'closed', valid_to: '2026-12-29T12:00:00Z' }),
    });
    const user = userEvent.setup();
    renderSection();

    await screen.findByText('Main account');
    await user.click(screen.getByRole('button', { name: 'Close' }));
    await confirmPopconfirm(user, 'Close');

    await waitFor(() => expect(mockedCloseBankAccount).toHaveBeenCalledWith('c-1', 'ba-1'));
    expect(await screen.findByText('Closed')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Close' })).not.toBeInTheDocument();
  });

  it('edits an active account and updates the row', async () => {
    mockedListBankAccounts.mockResolvedValue({ bank_accounts: [makeAccount()] });
    mockedUpdateBankAccount.mockResolvedValue({
      bank_account: makeAccount({ label: 'Updated account', bank_name: 'Updated Bank' }),
    });
    const user = userEvent.setup();
    renderSection();

    await screen.findByText('Main account');
    await user.click(screen.getByRole('button', { name: 'Edit' }));

    const labelInput = await screen.findByLabelText('Label');
    expect(labelInput).toHaveValue('Main account');
    await user.clear(labelInput);
    await user.type(labelInput, 'Updated account');
    const bankNameInput = screen.getByLabelText('Bank name');
    await user.clear(bankNameInput);
    await user.type(bankNameInput, 'Updated Bank');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() =>
      expect(mockedUpdateBankAccount).toHaveBeenCalledWith('c-1', 'ba-1', {
        label: 'Updated account',
        bank_name: 'Updated Bank',
        bank_identifier: '',
        account_number: '1234567890',
        iban: '',
        correspondent_account: '',
        currency_code: 'USD',
        expected_updated_at: '2026-12-28T12:00:00Z',
      }),
    );
    expect(await screen.findByText('Updated account')).toBeInTheDocument();
    expect(screen.getByText('Updated Bank')).toBeInTheDocument();
  });

  it('reloads accounts after an edit conflict', async () => {
    mockedListBankAccounts
      .mockResolvedValueOnce({ bank_accounts: [makeAccount()] })
      .mockResolvedValueOnce({ bank_accounts: [makeAccount({ label: 'Latest account' })] });
    mockedUpdateBankAccount.mockRejectedValue(new ApiError(409, 'conflict'));
    const user = userEvent.setup();
    renderSection();

    await screen.findByText('Main account');
    await user.click(screen.getByRole('button', { name: 'Edit' }));
    await user.click(await screen.findByRole('button', { name: 'Save' }));

    expect(
      await screen.findByText('The bank account was changed by another user. The list has been reloaded.'),
    ).toBeInTheDocument();
    await waitFor(() => expect(mockedListBankAccounts).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('Latest account')).toBeInTheDocument();
  });

  it('reloads accounts when editing a closed account', async () => {
    mockedListBankAccounts
      .mockResolvedValueOnce({ bank_accounts: [makeAccount()] })
      .mockResolvedValueOnce({ bank_accounts: [makeAccount({ state: 'closed', valid_to: '2026-12-29T12:00:00Z' })] });
    mockedUpdateBankAccount.mockRejectedValue(new ApiError(422, 'invalid_bank_account_state'));
    const user = userEvent.setup();
    renderSection();

    await screen.findByText('Main account');
    await user.click(screen.getByRole('button', { name: 'Edit' }));
    await user.click(await screen.findByRole('button', { name: 'Save' }));

    expect(
      await screen.findByText('The bank account state changed. The list has been reloaded.'),
    ).toBeInTheDocument();
    await waitFor(() => expect(mockedListBankAccounts).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('Closed')).toBeInTheDocument();
  });

  it('reloads accounts after a close conflict', async () => {
    mockedListBankAccounts
      .mockResolvedValueOnce({ bank_accounts: [makeAccount()] })
      .mockResolvedValueOnce({ bank_accounts: [makeAccount({ state: 'closed' })] });
    mockedCloseBankAccount.mockRejectedValue(new ApiError(409, 'bank_account_state_conflict'));
    const user = userEvent.setup();
    renderSection();

    await screen.findByText('Main account');
    await user.click(screen.getByRole('button', { name: 'Close' }));
    await confirmPopconfirm(user, 'Close');

    expect(
      await screen.findByText('The bank account state changed. The list has been reloaded.'),
    ).toBeInTheDocument();
    await waitFor(() => expect(mockedListBankAccounts).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('Closed')).toBeInTheDocument();
  });
});
