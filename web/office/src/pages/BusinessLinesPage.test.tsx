import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as authApi from '../api/auth';
import * as businessLinesApi from '../api/businessLines';
import type { BusinessLine } from '../api/businessLines';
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

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedListBusinessLines = vi.mocked(businessLinesApi.listBusinessLines);
const mockedCreateBusinessLine = vi.mocked(businessLinesApi.createBusinessLine);
const mockedUpdateBusinessLine = vi.mocked(businessLinesApi.updateBusinessLine);
const mockedTransitionBusinessLineState = vi.mocked(businessLinesApi.transitionBusinessLineState);

function makeLine(overrides: Partial<BusinessLine> = {}): BusinessLine {
  return {
    id: 'bl-1',
    name: 'Main business',
    state: 'active',
    created_at: '2026-12-28T12:00:00Z',
    updated_at: '2026-12-28T12:00:00Z',
    ...overrides,
  };
}

function renderApp(initialEntry = '/settings/business-lines') {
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

describe('BusinessLinesPage', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
    mockedListBusinessLines.mockResolvedValue({
      business_lines: [
        makeLine(),
        makeLine({
          id: 'bl-2',
          name: 'Old business',
          state: 'archived',
          created_at: '2026-12-20T12:00:00Z',
          updated_at: '2026-12-21T12:00:00Z',
        }),
      ],
    });
  });

  it('renders all business lines including archived ones', async () => {
    renderApp();

    expect(await screen.findByRole('heading', { name: 'Business Lines' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'Main business' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'Old business' })).toBeInTheDocument();
    expect(screen.getByText('Active')).toBeInTheDocument();
    expect(screen.getByText('Archived')).toBeInTheDocument();
  });

  it('hides archived business lines from the header selector', async () => {
    const user = userEvent.setup();
    renderApp();

    await screen.findByRole('cell', { name: 'Old business' });
    await user.click(screen.getByRole('combobox', { name: 'Business line' }));

    expect((await screen.findAllByTitle('Main business')).length).toBeGreaterThanOrEqual(2);
    expect(screen.queryByTitle('Old business')).not.toBeInTheDocument();
  });

  it('creates a business line and reloads the list', async () => {
    mockedListBusinessLines
      .mockResolvedValueOnce({
        business_lines: [makeLine()],
      })
      .mockResolvedValueOnce({
        business_lines: [makeLine(), makeLine({ id: 'bl-2', name: 'Retail' })],
      });
    mockedCreateBusinessLine.mockResolvedValue({ business_line: makeLine({ id: 'bl-2', name: 'Retail' }) });
    const user = userEvent.setup();
    renderApp();

    await screen.findByRole('cell', { name: 'Main business' });
    await user.click(screen.getByRole('button', { name: 'New business line' }));
    await user.type(await screen.findByLabelText('Name'), 'Retail');
    await user.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() => expect(mockedCreateBusinessLine).toHaveBeenCalledWith({ name: 'Retail' }));
    expect(await screen.findByRole('cell', { name: 'Retail' })).toBeInTheDocument();
    expect(mockedListBusinessLines).toHaveBeenCalledTimes(2);
  });

  it('shows a field error when the active business line name is already taken', async () => {
    mockedCreateBusinessLine.mockRejectedValue(new ApiError(409, 'business_line_name_taken'));
    const user = userEvent.setup();
    renderApp();

    await screen.findByRole('cell', { name: 'Main business' });
    await user.click(screen.getByRole('button', { name: 'New business line' }));
    await user.type(await screen.findByLabelText('Name'), 'main business');
    await user.click(screen.getByRole('button', { name: 'Create' }));

    expect(await screen.findByText('An active business line with this name already exists.')).toBeInTheDocument();
  });

  it('renames a business line with optimistic concurrency', async () => {
    mockedUpdateBusinessLine.mockResolvedValue({
      business_line: makeLine({ name: 'Wholesale', updated_at: '2026-12-29T12:00:00Z' }),
    });
    mockedListBusinessLines
      .mockResolvedValueOnce({ business_lines: [makeLine()] })
      .mockResolvedValueOnce({
        business_lines: [makeLine({ name: 'Wholesale', updated_at: '2026-12-29T12:00:00Z' })],
      });
    const user = userEvent.setup();
    renderApp();

    await screen.findByRole('cell', { name: 'Main business' });
    await user.click(screen.getByRole('button', { name: 'Rename' }));
    const input = await screen.findByLabelText('Name');
    expect((input as HTMLInputElement).value).toBe('Main business');
    await user.clear(input);
    await user.type(input, 'Wholesale');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() =>
      expect(mockedUpdateBusinessLine).toHaveBeenCalledWith('bl-1', {
        name: 'Wholesale',
        expected_updated_at: '2026-12-28T12:00:00Z',
      }),
    );
    expect(await screen.findByRole('cell', { name: 'Wholesale' })).toBeInTheDocument();
  });

  it('archives and restores a business line', async () => {
    mockedTransitionBusinessLineState.mockResolvedValue({
      business_line: makeLine({ state: 'archived' }),
    });
    mockedListBusinessLines.mockResolvedValue({
      business_lines: [
        makeLine(),
        makeLine({ id: 'bl-2', name: 'Second', state: 'active' }),
        makeLine({ id: 'bl-3', name: 'Old', state: 'archived' }),
      ],
    });
    const user = userEvent.setup();
    renderApp();

    await screen.findByRole('cell', { name: 'Main business' });
    await user.click(screen.getAllByRole('button', { name: 'Archive' })[0]);
    await confirmPopconfirm(user, 'Archive');

    await waitFor(() =>
      expect(mockedTransitionBusinessLineState).toHaveBeenCalledWith('bl-1', 'archived'),
    );

    mockedTransitionBusinessLineState.mockResolvedValue({
      business_line: makeLine({ id: 'bl-3', name: 'Old', state: 'active' }),
    });
    await user.click(await screen.findByRole('button', { name: 'Restore' }));
    await confirmPopconfirm(user, 'Restore');

    await waitFor(() =>
      expect(mockedTransitionBusinessLineState).toHaveBeenCalledWith('bl-3', 'active'),
    );
  });

  it('does not allow archiving the last active business line', async () => {
    mockedListBusinessLines.mockResolvedValue({ business_lines: [makeLine()] });
    renderApp();

    await screen.findByRole('cell', { name: 'Main business' });
    expect(screen.getByRole('button', { name: 'Archive' })).toBeDisabled();
  });

  it('shows an error when archiving races with another request', async () => {
    mockedListBusinessLines.mockResolvedValue({
      business_lines: [makeLine(), makeLine({ id: 'bl-2', name: 'Second business' })],
    });
    mockedTransitionBusinessLineState.mockRejectedValue(new ApiError(409, 'last_active_business_line'));
    const user = userEvent.setup();
    renderApp();

    await screen.findByRole('cell', { name: 'Main business' });
    await user.click(screen.getAllByRole('button', { name: 'Archive' })[0]);
    await confirmPopconfirm(user, 'Archive');

    expect(await screen.findByText('At least one active business line is required.')).toBeInTheDocument();
    await waitFor(() => expect(mockedListBusinessLines).toHaveBeenCalledTimes(2));
  });
});
