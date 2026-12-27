import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as authApi from '../api/auth';
import { ApiError } from '../api/client';
import { AuthProvider } from '../auth/AuthProvider';
import { LoginPage } from './LoginPage';

vi.mock('../api/auth', () => ({
  getMe: vi.fn(),
  requestLink: vi.fn(),
  verifyLink: vi.fn(),
  logout: vi.fn(),
}));

const mockedGetMe = vi.mocked(authApi.getMe);
const mockedRequestLink = vi.mocked(authApi.requestLink);
const mockedVerifyLink = vi.mocked(authApi.verifyLink);

function renderLogin() {
  return render(
    <MemoryRouter initialEntries={['/login']}>
      <AuthProvider>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/" element={<div>Office home</div>} />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  );
}

describe('LoginPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockedGetMe.mockRejectedValue(new ApiError(401, 'unauthorized'));
  });

  it('requests a sign-in link by email', async () => {
    mockedRequestLink.mockResolvedValue(undefined);
    const user = userEvent.setup();
    renderLogin();

    const emailInput = await screen.findByLabelText('Email');
    await user.type(emailInput, 'user@example.com');
    await user.click(screen.getByRole('button', { name: 'Send sign-in link' }));

    await waitFor(() => expect(mockedRequestLink).toHaveBeenCalledWith('user@example.com'));
    expect(await screen.findByText(/Check your email/)).toBeInTheDocument();
  });

  it('shows a field error when the server rejects the email', async () => {
    mockedRequestLink.mockRejectedValue(new ApiError(422, 'invalid_email'));
    const user = userEvent.setup();
    renderLogin();

    await user.type(await screen.findByLabelText('Email'), 'bad@example.com');
    await user.click(screen.getByRole('button', { name: 'Send sign-in link' }));

    expect(await screen.findByText('Enter a valid email address.')).toBeInTheDocument();
  });

  it('confirms a token from the hash only after clicking the button', async () => {
    window.history.replaceState(null, '', '/office/login#token=link-token');
    mockedVerifyLink.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
    const user = userEvent.setup();
    renderLogin();

    const confirmButton = await screen.findByRole('button', { name: 'Sign in' });
    expect(mockedVerifyLink).not.toHaveBeenCalled();
    expect(window.location.hash).toBe('');

    await user.click(confirmButton);

    await waitFor(() => expect(mockedVerifyLink).toHaveBeenCalledWith('link-token'));
    expect(await screen.findByText('Office home')).toBeInTheDocument();
  });

  it('shows an invalid link message for rejected tokens', async () => {
    window.history.replaceState(null, '', '/office/login#token=expired-token');
    mockedVerifyLink.mockRejectedValue(new ApiError(400, 'invalid_link'));
    const user = userEvent.setup();
    renderLogin();

    await user.click(await screen.findByRole('button', { name: 'Sign in' }));

    expect(await screen.findByText('This sign-in link is invalid or has expired.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Request a new link' })).toBeInTheDocument();
    expect(mockedVerifyLink).toHaveBeenCalledTimes(1);
  });

  it('redirects authenticated users to the office home', async () => {
    mockedGetMe.mockResolvedValue({ user: { id: 'user-1', email: 'user@example.com' } });
    renderLogin();

    expect(await screen.findByText('Office home')).toBeInTheDocument();
  });
});
