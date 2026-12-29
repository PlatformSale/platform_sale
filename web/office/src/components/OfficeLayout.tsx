import { useState } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router';
import { Alert, Button, Layout, Menu, Select, Space, Typography } from 'antd';

import { logout } from '../api/auth';
import { useAuth } from '../auth/AuthProvider';
import { BusinessLineProvider, useBusinessLine } from '../business/BusinessLineProvider';
import { isUnauthorizedError } from '../lib/apiErrors';

const { Header, Sider, Content } = Layout;
const { Text } = Typography;

function BusinessLineSelector() {
  const { activeLines, selectedLine, selectLine, loading, error, reload } = useBusinessLine();

  const placeholder = loading
    ? 'Loading business lines...'
    : error
      ? 'Business lines unavailable'
      : activeLines.length === 0
        ? 'No active business lines'
        : 'Select business line';

  return (
    <Space size="small">
      <Select
        aria-label="Business line"
        className="business-line-select"
        value={selectedLine?.id}
        options={activeLines.map((line) => ({ value: line.id, label: line.name }))}
        onChange={selectLine}
        loading={loading}
        disabled={loading || activeLines.length === 0}
        placeholder={placeholder}
      />
      {error && (
        <>
          <Text className="office-header-error">{error}</Text>
          <Button size="small" onClick={() => void reload()}>
            Retry
          </Button>
        </>
      )}
    </Space>
  );
}

function OfficeLayoutShell() {
  const navigate = useNavigate();
  const location = useLocation();
  const { user, signOut } = useAuth();
  const [loggingOut, setLoggingOut] = useState(false);
  const [logoutError, setLogoutError] = useState<string | null>(null);

  const selectedMenuKey =
    ['/customers', '/audit', '/settings/business-lines', '/settings/api-keys'].find((key) =>
      location.pathname.startsWith(key),
    ) ?? '';

  const handleLogout = async () => {
    setLoggingOut(true);
    setLogoutError(null);
    try {
      await logout();
      signOut();
      navigate('/login', { replace: true });
    } catch (err) {
      if (isUnauthorizedError(err)) {
        signOut();
        navigate('/login', { replace: true });
        return;
      }

      setLogoutError('Unable to sign out right now. Please try again.');
    } finally {
      setLoggingOut(false);
    }
  };

  return (
    <Layout className="office-layout">
      <Header className="office-header">
        <Space size="large" className="office-header-left">
          <Text className="office-brand">PlatformSale Office</Text>
          <BusinessLineSelector />
        </Space>
        <Space size="middle">
          <Text className="office-user">{user?.email}</Text>
          <Button loading={loggingOut} onClick={() => void handleLogout()}>
            Log out
          </Button>
        </Space>
      </Header>
      <Layout>
        <Sider width={200} theme="light" className="office-sider">
          <Menu
            mode="inline"
            selectedKeys={selectedMenuKey ? [selectedMenuKey] : []}
            defaultOpenKeys={location.pathname.startsWith('/settings') ? ['settings'] : []}
            items={[
              { key: '/customers', label: 'Customers' },
              { key: '/audit', label: 'Audit' },
              {
                key: 'settings',
                label: 'Settings',
                children: [
                  { key: '/settings/business-lines', label: 'Business Lines' },
                  { key: '/settings/api-keys', label: 'API Keys' },
                ],
              },
            ]}
            onClick={({ key }) => navigate(key)}
          />
        </Sider>
        <Content className="office-content">
          {logoutError && <Alert type="error" showIcon title={logoutError} className="login-alert" />}
          <Outlet />
        </Content>
      </Layout>
    </Layout>
  );
}

export function OfficeLayout() {
  return (
    <BusinessLineProvider>
      <OfficeLayoutShell />
    </BusinessLineProvider>
  );
}
