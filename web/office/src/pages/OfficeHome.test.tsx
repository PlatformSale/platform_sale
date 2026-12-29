import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as authApi from '../api/auth';
import * as businessLinesApi from '../api/businessLines';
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
const mockedLogout = vi.mocked(authApi.logout);
const mockedListBusinessLines = vi.mocked(businessLinesApi.listBusinessLines);

function renderApp(initialEntry: string) {
  return render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </MemoryRouter>,
  );
}

describe('OfficeHome', () => {
  beforeEach(() => {
    vi.clearAllMocks();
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
  });

  it('loads the current user and logs out', async () => {
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
    mockedLogout.mockResolvedValue(undefined);
    const user = userEvent.setup();
    renderApp('/');

    expect(await screen.findByText('You are signed in as user@example.com.')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Log out' }));

    await waitFor(() => expect(mockedLogout).toHaveBeenCalledTimes(1));
    expect(await screen.findByText('Sign in to Office')).toBeInTheDocument();
  });

  it('redirects unauthenticated users to login', async () => {
    mockedGetMe.mockRejectedValue(new ApiError(401, 'unauthorized'));
    renderApp('/');

    expect(await screen.findByText('Sign in to Office')).toBeInTheDocument();
  });

  it('keeps the user on the page when logout fails', async () => {
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
    mockedLogout.mockRejectedValue(new ApiError(500, 'internal_error'));
    const user = userEvent.setup();
    renderApp('/');

    await screen.findByText('You are signed in as user@example.com.');
    await user.click(screen.getByRole('button', { name: 'Log out' }));

    expect(await screen.findByText('Unable to sign out right now. Please try again.')).toBeInTheDocument();
  });
});
