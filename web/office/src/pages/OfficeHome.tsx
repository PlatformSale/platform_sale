import { useState } from 'react';
import { useNavigate } from 'react-router';
import { Alert, Button, Card, Layout, Space, Typography } from 'antd';

import { logout } from '../api/auth';
import { ApiError } from '../api/client';
import { useAuth } from '../auth/AuthProvider';

const { Header, Content } = Layout;
const { Title, Paragraph, Text } = Typography;

export function OfficeHome() {
  const navigate = useNavigate();
  const { user, signOut } = useAuth();
  const [loggingOut, setLoggingOut] = useState(false);
  const [logoutError, setLogoutError] = useState<string | null>(null);

  const handleLogout = async () => {
    setLoggingOut(true);
    setLogoutError(null);
    try {
      await logout();
      signOut();
      navigate('/login', { replace: true });
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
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
        <Text className="office-brand">PlatformSale Office</Text>
        <Space size="middle">
          <Text className="office-user">{user?.email}</Text>
          <Button loading={loggingOut} onClick={() => void handleLogout()}>
            Log out
          </Button>
        </Space>
      </Header>
      <Content className="office-content">
        <Card>
          <Title level={2}>Welcome to Office</Title>
          <Paragraph>You are signed in as {user?.email}.</Paragraph>
          {logoutError && <Alert type="error" showIcon title={logoutError} className="login-alert" />}
          <Paragraph type="secondary" className="office-placeholder">
            This is the starting point for the office workspace.
          </Paragraph>
        </Card>
      </Content>
    </Layout>
  );
}
