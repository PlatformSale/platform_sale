import { Button, Result, Spin } from 'antd';
import { Navigate, Outlet } from 'react-router';

import { useAuth } from '../auth/AuthProvider';

export function RequireAuth() {
  const { status, error, refresh } = useAuth();

  if (status === 'loading') {
    return (
      <div className="centered-page">
        <Spin size="large" />
      </div>
    );
  }

  if (status === 'error') {
    return (
      <Result
        status="error"
        title="Unable to load your session"
        subTitle={error ?? 'Please try again.'}
        extra={
          <Button type="primary" onClick={() => void refresh()}>
            Try again
          </Button>
        }
      />
    );
  }

  if (status === 'unauthenticated') {
    return <Navigate to="/login" replace />;
  }

  return <Outlet />;
}
