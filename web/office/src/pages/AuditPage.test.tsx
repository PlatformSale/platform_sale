import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as auditApi from '../api/audit';
import * as authApi from '../api/auth';
import * as businessLinesApi from '../api/businessLines';
import { ApiError } from '../api/client';
import type { AuditEntry } from '../api/audit';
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

vi.mock('../api/audit', () => ({
  listAuditEntries: vi.fn(),
}));

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedListBusinessLines = vi.mocked(businessLinesApi.listBusinessLines);
const mockedListAuditEntries = vi.mocked(auditApi.listAuditEntries);

function makeEntry(overrides: Partial<AuditEntry> = {}): AuditEntry {
  return {
    id: 'a-1',
    actor_type: 'user',
    actor_id: 'u-1',
    actor_label: 'billing@acme.test',
    root_entity_type: 'customer',
    root_entity_id: 'c-1',
    entity_type: 'customer',
    entity_id: 'c-1',
    action: 'customer.created',
    changes: { name: [null, 'Acme LLC'] },
    created_at: '2026-12-28T12:00:00Z',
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

describe('AuditPage', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
    mockedListBusinessLines.mockResolvedValue({ business_lines: [] });
  });

  it('loads audit entries for all entities without filters', async () => {
    mockedListAuditEntries.mockResolvedValue({
      entries: [makeEntry()],
      total: 1,
      limit: 20,
      offset: 0,
    });

    renderApp('/audit');

    expect(await screen.findByText('billing@acme.test')).toBeInTheDocument();
    expect(screen.getByText('Customer created')).toBeInTheDocument();
    expect(screen.getByText(/Acme LLC/)).toBeInTheDocument();
    expect(mockedListAuditEntries).toHaveBeenCalledWith({ limit: 20, offset: 0 });
  });

  it('renders a system actor without a label as System', async () => {
    mockedListAuditEntries.mockResolvedValue({
      entries: [makeEntry({ actor_type: 'system', actor_id: null, actor_label: undefined, action: 'customer.archived' })],
      total: 1,
      limit: 20,
      offset: 0,
    });

    renderApp('/audit');

    expect(await screen.findByText('System')).toBeInTheDocument();
    expect(screen.getByText('Customer archived')).toBeInTheDocument();
  });

  it('renders a non-pair change value as-is instead of destructuring it', async () => {
    mockedListAuditEntries.mockResolvedValue({
      entries: [makeEntry({ changes: { note: 'archived manually' } })],
      total: 1,
      limit: 20,
      offset: 0,
    });

    renderApp('/audit');

    expect(await screen.findByText('archived manually')).toBeInTheDocument();
  });

  it('links a customer entity to its customer page', async () => {
    mockedListAuditEntries.mockResolvedValue({
      entries: [makeEntry()],
      total: 1,
      limit: 20,
      offset: 0,
    });

    renderApp('/audit');

    const link = await screen.findByRole('link', { name: /Customer/ });
    expect(link.getAttribute('href')).toBe('/customers/c-1');
  });

  it('requests the next page with the correct offset', async () => {
    mockedListAuditEntries.mockImplementation((params) =>
      Promise.resolve(
        params?.offset === 20
          ? {
              entries: [makeEntry({ id: 'a-2', actor_label: 'second@example.com' })],
              total: 25,
              limit: 20,
              offset: 20,
            }
          : {
              entries: [makeEntry()],
              total: 25,
              limit: 20,
              offset: 0,
            },
      ),
    );

    const user = userEvent.setup();
    renderApp('/audit');

    await screen.findByText('billing@acme.test');
    await user.click(screen.getByRole('button', { name: 'Page 2' }));

    expect(await screen.findByText('second@example.com')).toBeInTheDocument();
    expect(mockedListAuditEntries).toHaveBeenLastCalledWith({ limit: 20, offset: 20 });
  });

  it('shows an error with retry and then an empty state', async () => {
    mockedListAuditEntries
      .mockRejectedValueOnce(new ApiError(500, 'internal_error'))
      .mockResolvedValueOnce({ entries: [], total: 0, limit: 20, offset: 0 });

    const user = userEvent.setup();
    renderApp('/audit');

    expect(
      await screen.findByText('Unable to load audit events right now. Please try again.'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Retry' }));

    expect(await screen.findByText('No audit events yet.')).toBeInTheDocument();
  });
});
