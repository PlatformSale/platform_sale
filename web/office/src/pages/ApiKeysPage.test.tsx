import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as apiKeysApi from '../api/apiKeys';
import * as authApi from '../api/auth';
import * as businessLinesApi from '../api/businessLines';
import type { APIKey } from '../api/apiKeys';
import { ApiError } from '../api/client';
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

vi.mock('../api/apiKeys', () => ({
  listAPIKeys: vi.fn(),
  createAPIKey: vi.fn(),
  revokeAPIKey: vi.fn(),
}));

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedListBusinessLines = vi.mocked(businessLinesApi.listBusinessLines);
const mockedListAPIKeys = vi.mocked(apiKeysApi.listAPIKeys);
const mockedCreateAPIKey = vi.mocked(apiKeysApi.createAPIKey);
const mockedRevokeAPIKey = vi.mocked(apiKeysApi.revokeAPIKey);

function makeKey(overrides: Partial<APIKey> = {}): APIKey {
  return {
    id: 'key-1',
    name: 'CI key',
    key_id: '0123456789abcdef',
    key_prefix: 'ps_live_0123456789abcdef',
    scopes: ['customers:read'],
    state: 'active',
    created_by_user_id: 'user-1',
    created_at: '2026-12-28T12:00:00Z',
    expires_at: null,
    revoked_at: null,
    last_used_at: null,
    business_line_id: null,
    ...overrides,
  };
}

function renderApp(initialEntry = '/settings/api-keys') {
  return render(
    <MemoryRouter initialEntries={[initialEntry]}>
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

describe('ApiKeysPage', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
    mockedListBusinessLines.mockResolvedValue({ business_lines: [] });
    mockedListAPIKeys.mockResolvedValue({
      api_keys: [
        makeKey(),
        makeKey({
          id: 'key-2',
          name: 'Revoked key',
          key_prefix: 'ps_live_fedcba9876543210',
          key_id: 'fedcba9876543210',
          scopes: ['customers:read', 'customers:write'],
          state: 'revoked',
          revoked_at: '2026-12-29T12:00:00Z',
        }),
      ],
      available_scopes: ['customers:read', 'customers:write'],
    });
  });

  it('renders API keys with prefix, scopes and states', async () => {
    renderApp();

    expect(await screen.findByRole('heading', { name: 'API Keys' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'CI key' })).toBeInTheDocument();
    expect(screen.getByText('ps_live_0123456789abcdef')).toBeInTheDocument();
    expect(screen.getByText('ps_live_fedcba9876543210')).toBeInTheDocument();
    expect(screen.getByText('Active')).toBeInTheDocument();
    expect(screen.getByText('Revoked')).toBeInTheDocument();
    expect(screen.getAllByText('customers:read').length).toBeGreaterThanOrEqual(2);
    expect(screen.getAllByRole('button', { name: 'Revoke' })).toHaveLength(1);
  });

  it('creates a key and shows the one-time secret', async () => {
    mockedCreateAPIKey.mockResolvedValue({
      api_key: makeKey({ id: 'key-3', name: 'Billing key' }),
      secret: 'ps_live_0123456789abcdef_supersecret',
    });
    mockedListAPIKeys.mockResolvedValue({
      api_keys: [makeKey(), makeKey({ id: 'key-3', name: 'Billing key' })],
      available_scopes: ['customers:read', 'customers:write'],
    });
    const user = userEvent.setup();
    renderApp();

    await screen.findByRole('cell', { name: 'CI key' });
    await user.click(screen.getByRole('button', { name: 'Create API key' }));
    await user.type(await screen.findByLabelText('Name'), 'Billing key');
    await user.click(screen.getByRole('checkbox', { name: 'customers:write' }));
    await user.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() =>
      expect(mockedCreateAPIKey).toHaveBeenCalledWith({
        name: 'Billing key',
        scopes: ['customers:write'],
        expires_at: null,
        business_line_id: null,
      }),
    );

    expect(await screen.findByText('Copy this secret now')).toBeInTheDocument();
    const secretInput = screen.getByLabelText('API key secret');
    expect((secretInput as HTMLInputElement).value).toBe('ps_live_0123456789abcdef_supersecret');

    await user.click(screen.getByRole('button', { name: 'Done' }));
    await waitFor(() => expect(mockedListAPIKeys).toHaveBeenCalledTimes(2));
  });

  it('creates a key scoped to an active business line and shows its name', async () => {
    mockedListBusinessLines.mockResolvedValue({
      business_lines: [
        {
          id: 'bl-1',
          name: 'Retail',
          state: 'active',
          created_at: '2026-12-28T12:00:00Z',
          updated_at: '2026-12-28T12:00:00Z',
        },
        {
          id: 'bl-2',
          name: 'Wholesale',
          state: 'active',
          created_at: '2026-12-28T12:00:00Z',
          updated_at: '2026-12-28T12:00:00Z',
        },
        {
          id: 'bl-3',
          name: 'Archived line',
          state: 'archived',
          created_at: '2026-12-28T12:00:00Z',
          updated_at: '2026-12-28T12:00:00Z',
        },
      ],
    });
    mockedListAPIKeys.mockResolvedValue({
      api_keys: [makeKey({ business_line_id: 'bl-1' }), makeKey({ id: 'key-2', name: 'Company-wide key' })],
      available_scopes: ['customers:read', 'customers:write'],
    });
    mockedCreateAPIKey.mockResolvedValue({
      api_key: makeKey({ id: 'key-3', name: 'Retail key', business_line_id: 'bl-2' }),
      secret: 'ps_live_0123456789abcdef_supersecret',
    });
    const user = userEvent.setup();
    renderApp();

    expect(await screen.findByRole('cell', { name: 'Retail' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'Company-wide key' })).toBeInTheDocument();
    const companyWideRow = screen.getByRole('row', { name: /Company-wide key/ });
    const companyWideBusinessLineCell = within(companyWideRow).getAllByRole('cell')[3];
    expect(companyWideBusinessLineCell).toHaveTextContent('—');

    await user.click(screen.getByRole('button', { name: 'Create API key' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'Retail key');
    await user.click(within(dialog).getByRole('checkbox', { name: 'customers:read' }));
    await user.click(within(dialog).getByRole('combobox', { name: 'Business line' }));
    const wholesaleOption = await screen.findByTitle('Wholesale');
    expect(screen.queryByTitle('Archived line')).not.toBeInTheDocument();
    await user.click(wholesaleOption);
    await user.click(within(dialog).getByRole('button', { name: 'Create' }));

    await waitFor(() =>
      expect(mockedCreateAPIKey).toHaveBeenCalledWith({
        name: 'Retail key',
        scopes: ['customers:read'],
        expires_at: null,
        business_line_id: 'bl-2',
      }),
    );
  });

  it('shows a field error when the name is invalid', async () => {
    mockedCreateAPIKey.mockRejectedValue(new ApiError(422, 'invalid_name'));
    const user = userEvent.setup();
    renderApp();

    await screen.findByRole('cell', { name: 'CI key' });
    await user.click(screen.getByRole('button', { name: 'Create API key' }));
    await user.type(await screen.findByLabelText('Name'), 'Bad');
    await user.click(screen.getByRole('checkbox', { name: 'customers:read' }));
    await user.click(screen.getByRole('button', { name: 'Create' }));

    expect(await screen.findByText('Enter a valid name.')).toBeInTheDocument();
  });

  it('revokes an active key after confirmation', async () => {
    mockedRevokeAPIKey.mockResolvedValue({
      api_key: makeKey({ state: 'revoked', revoked_at: '2026-12-29T12:00:00Z' }),
    });
    const user = userEvent.setup();
    renderApp();

    await screen.findByRole('cell', { name: 'CI key' });
    await user.click(screen.getByRole('button', { name: 'Revoke' }));
    await confirmPopconfirm(user, 'Revoke');

    await waitFor(() => expect(mockedRevokeAPIKey).toHaveBeenCalledWith('key-1'));
    await waitFor(() => expect(mockedListAPIKeys).toHaveBeenCalledTimes(2));
  });

  it('shows an error and retries loading', async () => {
    mockedListAPIKeys
      .mockRejectedValueOnce(new ApiError(500, 'internal_error'))
      .mockResolvedValueOnce({
        api_keys: [],
        available_scopes: ['customers:read', 'customers:write'],
      });
    const user = userEvent.setup();
    renderApp();

    expect(
      await screen.findByText('Unable to load API keys right now. Please try again.'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Retry' }));

    expect(await screen.findByText('No API keys yet.')).toBeInTheDocument();
  });
});
