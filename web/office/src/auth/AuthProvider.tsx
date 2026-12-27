import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';

import { getMe, type User } from '../api/auth';
import { ApiError } from '../api/client';

type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated' | 'error';

interface AuthContextValue {
  status: AuthStatus;
  user: User | null;
  error: string | null;
  refresh: () => Promise<void>;
  signIn: (user: User) => void;
  signOut: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>('loading');
  const [user, setUser] = useState<User | null>(null);
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(async () => {
    setStatus('loading');
    setError(null);

    try {
      const response = await getMe();
      setUser(response.user);
      setStatus('authenticated');
    } catch (err) {
      setUser(null);
      if (err instanceof ApiError && err.status === 401) {
        setStatus('unauthenticated');
        return;
      }

      setError(err instanceof Error ? err.message : 'Unable to check your session.');
      setStatus('error');
    }
  }, []);

  useEffect(() => {
    let active = true;

    const load = async () => {
      try {
        const response = await getMe();
        if (!active) {
          return;
        }
        setUser(response.user);
        setStatus('authenticated');
      } catch (err) {
        if (!active) {
          return;
        }
        setUser(null);
        if (err instanceof ApiError && err.status === 401) {
          setStatus('unauthenticated');
          return;
        }
        setError(err instanceof Error ? err.message : 'Unable to check your session.');
        setStatus('error');
      }
    };

    void load();

    return () => {
      active = false;
    };
  }, []);

  const signIn = useCallback((nextUser: User) => {
    setUser(nextUser);
    setError(null);
    setStatus('authenticated');
  }, []);

  const signOut = useCallback(() => {
    setUser(null);
    setError(null);
    setStatus('unauthenticated');
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({ status, user, error, refresh, signIn, signOut }),
    [status, user, error, refresh, signIn, signOut],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error('useAuth must be used within AuthProvider');
  }

  return context;
}
