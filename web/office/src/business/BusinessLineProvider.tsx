import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { useNavigate } from 'react-router';

import { listBusinessLines, type BusinessLine } from '../api/businessLines';
import { useAuth } from '../auth/AuthProvider';
import { isUnauthorizedError } from '../lib/apiErrors';

export const BUSINESS_LINE_STORAGE_KEY = 'office.businessLineId';

export interface BusinessLineContextValue {
  lines: BusinessLine[];
  selectedLine: BusinessLine | null;
  selectLine: (id: string) => void;
  loading: boolean;
  error: string | null;
  reload: () => Promise<void>;
}

const BusinessLineContext = createContext<BusinessLineContextValue | null>(null);

function pickSelectedId(loaded: BusinessLine[]): string | null {
  const stored = window.localStorage.getItem(BUSINESS_LINE_STORAGE_KEY);
  if (stored && loaded.some((line) => line.id === stored)) {
    return stored;
  }

  return (loaded.find((line) => line.state === 'active') ?? loaded[0])?.id ?? null;
}

export function BusinessLineProvider({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  const [lines, setLines] = useState<BusinessLine[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const requestIdRef = useRef(0);

  const reload = useCallback(async () => {
    const requestId = ++requestIdRef.current;
    setLoading(true);
    setError(null);

    try {
      const response = await listBusinessLines();
      if (requestId !== requestIdRef.current) {
        return;
      }

      setLines(response.business_lines);
      setSelectedId((current) => {
        const stillValid =
          current && response.business_lines.some((line) => line.id === current) ? current : null;
        const next = stillValid ?? pickSelectedId(response.business_lines);
        if (next) {
          window.localStorage.setItem(BUSINESS_LINE_STORAGE_KEY, next);
        } else {
          window.localStorage.removeItem(BUSINESS_LINE_STORAGE_KEY);
        }
        return next;
      });
    } catch (err) {
      if (requestId !== requestIdRef.current) {
        return;
      }

      if (isUnauthorizedError(err)) {
        signOut();
        navigate('/login', { replace: true });
        return;
      }

      setError('Unable to load business lines. Please try again.');
    } finally {
      if (requestId === requestIdRef.current) {
        setLoading(false);
      }
    }
  }, [navigate, signOut]);

  useEffect(() => {
    void reload();
    return () => {
      requestIdRef.current += 1;
    };
  }, [reload]);

  const selectLine = useCallback(
    (id: string) => {
      if (!lines.some((line) => line.id === id)) {
        return;
      }
      setSelectedId(id);
      window.localStorage.setItem(BUSINESS_LINE_STORAGE_KEY, id);
    },
    [lines],
  );

  const selectedLine = useMemo(
    () => lines.find((line) => line.id === selectedId) ?? null,
    [lines, selectedId],
  );

  const value = useMemo<BusinessLineContextValue>(
    () => ({ lines, selectedLine, selectLine, loading, error, reload }),
    [lines, selectedLine, selectLine, loading, error, reload],
  );

  return <BusinessLineContext.Provider value={value}>{children}</BusinessLineContext.Provider>;
}

export function useBusinessLine(): BusinessLineContextValue {
  const context = useContext(BusinessLineContext);
  if (!context) {
    throw new Error('useBusinessLine must be used within BusinessLineProvider');
  }

  return context;
}
