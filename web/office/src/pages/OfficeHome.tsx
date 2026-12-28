import { Card, Typography } from 'antd';

import { useAuth } from '../auth/AuthProvider';

const { Title, Paragraph } = Typography;

export function OfficeHome() {
  const { user } = useAuth();

  return (
    <Card>
      <Title level={2}>Welcome to Office</Title>
      <Paragraph>You are signed in as {user?.email}.</Paragraph>
      <Paragraph type="secondary" className="office-placeholder">
        This is the starting point for the office workspace.
      </Paragraph>
    </Card>
  );
}
