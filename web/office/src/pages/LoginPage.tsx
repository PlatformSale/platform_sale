import { useEffect, useState } from 'react';
import { Navigate, useNavigate } from 'react-router';

import { ApiError } from '../api/client';
import { requestLink, verifyLink } from '../api/auth';
import { useAuth } from '../auth/AuthProvider';
import { Alert, Button, Card, Form, Input, Spin, Typography } from 'antd';

const { Title, Paragraph, Text } = Typography;

function readTokenFromHash(): string | null {
  const hash = window.location.hash.startsWith('#') ? window.location.hash.slice(1) : window.location.hash;
  if (hash === '') {
    return null;
  }

  const token = new URLSearchParams(hash).get('token');
  if (token === null) {
    return null;
  }

  const trimmed = token.trim();
  return trimmed === '' ? null : trimmed;
}

interface EmailFormValues {
  email: string;
}

export function LoginPage() {
  const navigate = useNavigate();
  const { status, signIn } = useAuth();
  const [form] = Form.useForm<EmailFormValues>();
  const [token, setToken] = useState<string | null>(() => readTokenFromHash());
  const [tokenError, setTokenError] = useState<string | null>(null);
  const [verifying, setVerifying] = useState(false);
  const [verifyError, setVerifyError] = useState<string | null>(null);
  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState<string | null>(null);
  const [sentEmail, setSentEmail] = useState<string | null>(null);

  useEffect(() => {
    if (readTokenFromHash() !== null) {
      window.history.replaceState(null, '', `${window.location.pathname}${window.location.search}`);
    }
  }, []);

  if (status === 'loading') {
    return (
      <div className="centered-page">
        <Spin size="large" />
      </div>
    );
  }

  if (status === 'authenticated') {
    return <Navigate to="/" replace />;
  }

  const handleVerify = async () => {
    if (token === null) {
      return;
    }

    setVerifying(true);
    setVerifyError(null);
    try {
      const response = await verifyLink(token);
      signIn(response.user);
      navigate('/', { replace: true });
    } catch (err) {
      if (err instanceof ApiError && err.status === 400) {
        setToken(null);
        setTokenError('This sign-in link is invalid or has expired.');
      } else {
        setVerifyError('Unable to sign in right now. Please try again.');
      }
    } finally {
      setVerifying(false);
    }
  };

  const handleSend = async ({ email }: EmailFormValues) => {
    setSending(true);
    setSendError(null);
    try {
      await requestLink(email);
      setSentEmail(email);
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) {
        form.setFields([{ name: 'email', errors: ['Enter a valid email address.'] }]);
      } else if (err instanceof ApiError && err.status === 400) {
        setSendError('Enter a valid email address.');
      } else {
        setSendError('Unable to send a sign-in link right now. Please try again.');
      }
    } finally {
      setSending(false);
    }
  };

  if (token !== null) {
    return (
      <div className="centered-page">
        <Card className="login-card">
          <Title level={3}>Confirm sign in</Title>
          <Paragraph>Click the button below to finish signing in to your office.</Paragraph>
          {verifyError && <Alert type="error" showIcon title={verifyError} className="login-alert" />}
          <Button type="primary" size="large" block loading={verifying} onClick={() => void handleVerify()}>
            Sign in
          </Button>
        </Card>
      </div>
    );
  }

  if (tokenError !== null) {
    return (
      <div className="centered-page">
        <Card className="login-card">
          <Title level={3}>Sign-in link problem</Title>
          <Alert type="error" showIcon title={tokenError} className="login-alert" />
          <Button type="primary" block onClick={() => setTokenError(null)}>
            Request a new link
          </Button>
        </Card>
      </div>
    );
  }

  if (sentEmail !== null) {
    return (
      <div className="centered-page">
        <Card className="login-card">
          <Title level={3}>Check your email</Title>
          <Alert
            type="success"
            showIcon
            title={`We sent a sign-in link to ${sentEmail}. Open it to continue.`}
            className="login-alert"
          />
          <Button block onClick={() => setSentEmail(null)}>
            Use another email
          </Button>
        </Card>
      </div>
    );
  }

  return (
    <div className="centered-page">
      <Card className="login-card">
        <Title level={3}>Sign in to Office</Title>
        <Paragraph type="secondary">Enter your work email and we will send you a sign-in link.</Paragraph>
        {sendError && <Alert type="error" showIcon title={sendError} className="login-alert" />}
        <Form form={form} layout="vertical" onFinish={(values) => void handleSend(values)} requiredMark={false}>
          <Form.Item
            label="Email"
            name="email"
            rules={[
              { required: true, message: 'Enter your email address.' },
              { type: 'email', message: 'Enter a valid email address.' },
            ]}
          >
            <Input size="large" type="email" autoComplete="email" placeholder="you@company.com" />
          </Form.Item>
          <Button type="primary" htmlType="submit" size="large" block loading={sending}>
            Send sign-in link
          </Button>
        </Form>
        <Paragraph type="secondary" className="login-hint">
          If you do not have an account yet, ask your administrator to invite you.
        </Paragraph>
        <Text type="secondary" className="login-hint">
          Sign-in links expire shortly after they are sent.
        </Text>
      </Card>
    </div>
  );
}
