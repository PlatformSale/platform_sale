import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router';
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Empty,
  Form,
  Input,
  Modal,
  Popconfirm,
  Select,
  Space,
  Spin,
  Table,
  Tag,
  Typography,
  type TableProps,
} from 'antd';

import { createAPIKey, listAPIKeys, revokeAPIKey, type APIKey } from '../api/apiKeys';
import { ApiError } from '../api/client';
import { useAuth } from '../auth/AuthProvider';
import { useBusinessLine } from '../business/BusinessLineProvider';
import { isUnauthorizedError } from '../lib/apiErrors';
import { displayText, formatDateTime } from '../lib/format';

const { Title, Text, Paragraph } = Typography;

const STATE_LABELS: Record<APIKey['state'], string> = {
  active: 'Active',
  revoked: 'Revoked',
  expired: 'Expired',
};

const STATE_COLORS: Record<APIKey['state'], string> = {
  active: 'green',
  revoked: 'red',
  expired: 'default',
};

interface CreateAPIKeyValues {
  name: string;
  scopes: string[];
  expires_at?: string;
  business_line_id?: string;
}

function parseExpiry(value: string | undefined): string | null | undefined {
  const trimmed = (value ?? '').trim();
  if (trimmed === '') {
    return null;
  }

  const parsed = new Date(trimmed);
  if (Number.isNaN(parsed.getTime())) {
    return undefined;
  }

  return parsed.toISOString();
}

export function ApiKeysPage() {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  const { lines: businessLines, activeLines } = useBusinessLine();
  const [createForm] = Form.useForm<CreateAPIKeyValues>();
  const [keys, setKeys] = useState<APIKey[]>([]);
  const [availableScopes, setAvailableScopes] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [nameError, setNameError] = useState<string | null>(null);
  const [scopesError, setScopesError] = useState<string | null>(null);
  const [expiresError, setExpiresError] = useState<string | null>(null);
  const [businessLineError, setBusinessLineError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [createdSecret, setCreatedSecret] = useState<{ key: APIKey; secret: string } | null>(null);
  const [copied, setCopied] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [reloadNonce, setReloadNonce] = useState(0);

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError(null);

    listAPIKeys()
      .then((response) => {
        if (!active) {
          return;
        }
        setKeys(response.api_keys);
        setAvailableScopes(response.available_scopes);
      })
      .catch((err: unknown) => {
        if (!active) {
          return;
        }
        if (isUnauthorizedError(err)) {
          signOut();
          navigate('/login', { replace: true });
          return;
        }
        setError('Unable to load API keys right now. Please try again.');
      })
      .finally(() => {
        if (active) {
          setLoading(false);
        }
      });

    return () => {
      active = false;
    };
  }, [reloadNonce, navigate, signOut]);

  const reload = () => setReloadNonce((value) => value + 1);

  const handleUnauthorized = () => {
    signOut();
    navigate('/login', { replace: true });
  };

  const openCreate = () => {
    createForm.resetFields();
    setNameError(null);
    setScopesError(null);
    setExpiresError(null);
    setBusinessLineError(null);
    setFormError(null);
    setCreateOpen(true);
  };

  const handleCreate = async (values: CreateAPIKeyValues) => {
    const expiresAt = parseExpiry(values.expires_at);
    if (expiresAt === undefined) {
      setExpiresError('Enter a valid date and time.');
      return;
    }

    setSubmitting(true);
    setNameError(null);
    setScopesError(null);
    setExpiresError(null);
    setBusinessLineError(null);
    setFormError(null);

    try {
      const response = await createAPIKey({
        name: values.name.trim(),
        scopes: values.scopes ?? [],
        expires_at: expiresAt,
        business_line_id: values.business_line_id ? values.business_line_id : null,
      });
      setCreateOpen(false);
      setCopied(false);
      setCreatedSecret({ key: response.api_key, secret: response.secret });
    } catch (err) {
      if (isUnauthorizedError(err)) {
        handleUnauthorized();
        return;
      }

      if (err instanceof ApiError) {
        switch (err.code) {
          case 'invalid_name':
            setNameError('Enter a valid name.');
            return;
          case 'invalid_scopes':
            setScopesError('Select at least one valid scope.');
            return;
          case 'invalid_expires_at':
            setExpiresError('Expiry must be in the future.');
            return;
          case 'invalid_business_line_id':
            setBusinessLineError('Select a valid business line.');
            return;
          default:
            setFormError(
              err.status >= 500
                ? 'Unable to create the API key right now. Please try again.'
                : 'This request could not be completed. Check the form and try again.',
            );
            return;
        }
      }

      setFormError('Unable to create the API key right now. Please try again.');
    } finally {
      setSubmitting(false);
    }
  };

  const closeSecretModal = () => {
    setCreatedSecret(null);
    setCopied(false);
    reload();
  };

  const handleCopySecret = async () => {
    if (!createdSecret) {
      return;
    }

    try {
      await navigator.clipboard?.writeText(createdSecret.secret);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  };

  const handleRevoke = async (key: APIKey) => {
    setBusyId(key.id);
    setActionError(null);

    try {
      await revokeAPIKey(key.id);
      await reload();
    } catch (err) {
      if (isUnauthorizedError(err)) {
        handleUnauthorized();
        return;
      }

      if (err instanceof ApiError) {
        if (err.code === 'not_found') {
          setActionError('The API key was not found. The list has been reloaded.');
        } else {
          setActionError('Unable to revoke the API key right now. Please try again.');
        }
      } else {
        setActionError('Unable to revoke the API key right now. Please try again.');
      }
    } finally {
      setBusyId(null);
    }
  };

  const columns: TableProps<APIKey>['columns'] = [
    {
      title: 'Name',
      dataIndex: 'name',
      key: 'name',
    },
    {
      title: 'Key prefix',
      dataIndex: 'key_prefix',
      key: 'key_prefix',
      render: (prefix: string) => <Text code>{prefix}</Text>,
    },
    {
      title: 'Scopes',
      dataIndex: 'scopes',
      key: 'scopes',
      render: (scopes: string[]) => (
        <Space size={[4, 4]} wrap>
          {scopes.map((scope) => (
            <Tag key={scope}>{scope}</Tag>
          ))}
        </Space>
      ),
    },
    {
      title: 'Business line',
      dataIndex: 'business_line_id',
      key: 'business_line_id',
      render: (businessLineId: string | null) => {
        if (!businessLineId) {
          return displayText(businessLineId);
        }
        const line = businessLines.find((item) => item.id === businessLineId);
        return line ? line.name : businessLineId;
      },
    },
    {
      title: 'State',
      dataIndex: 'state',
      key: 'state',
      render: (state: APIKey['state']) => (
        <Tag color={STATE_COLORS[state]}>{STATE_LABELS[state] ?? state}</Tag>
      ),
    },
    {
      title: 'Created',
      dataIndex: 'created_at',
      key: 'created_at',
      render: (createdAt: string) => formatDateTime(createdAt),
    },
    {
      title: 'Expires',
      dataIndex: 'expires_at',
      key: 'expires_at',
      render: (expiresAt: string | null) => formatDateTime(expiresAt),
    },
    {
      title: 'Last used',
      dataIndex: 'last_used_at',
      key: 'last_used_at',
      render: (lastUsedAt: string | null) => formatDateTime(lastUsedAt),
    },
    {
      title: 'Actions',
      key: 'actions',
      render: (_value: unknown, record) =>
        record.state === 'active' ? (
          <Popconfirm
            title="Revoke this API key?"
            description="Requests using this key will stop working immediately."
            okText="Revoke"
            cancelText="Cancel"
            onConfirm={() => void handleRevoke(record)}
          >
            <Button danger loading={busyId === record.id}>
              Revoke
            </Button>
          </Popconfirm>
        ) : null,
    },
  ];

  const createButton = (
    <Button type="primary" onClick={openCreate}>
      Create API key
    </Button>
  );

  if (loading && keys.length === 0) {
    return <Spin />;
  }

  return (
    <>
      <div className="page-header">
        <div>
          <Title level={2} className="page-title">
            API Keys
          </Title>
          <Text type="secondary">Manage API keys for the external API</Text>
        </div>
        {createButton}
      </div>

      {error && (
        <Alert
          type="error"
          showIcon
          title={error}
          className="page-alert"
          action={
            <Button size="small" onClick={reload}>
              Retry
            </Button>
          }
        />
      )}

      {actionError && <Alert type="error" showIcon title={actionError} className="page-alert" />}

      {!error && !loading && keys.length === 0 ? (
        <Card>
          <Empty
            className="empty-state"
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description="No API keys yet."
          >
            {createButton}
          </Empty>
        </Card>
      ) : (
        <Card>
          <Table<APIKey>
            rowKey="id"
            columns={columns}
            dataSource={keys}
            loading={loading}
            pagination={false}
          />
        </Card>
      )}

      <Modal
        title="Create API key"
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        footer={null}
        destroyOnHidden
      >
        <Form<CreateAPIKeyValues>
          form={createForm}
          layout="vertical"
          initialValues={{ business_line_id: '' }}
          onFinish={(values) => void handleCreate(values)}
        >
          {formError && <Alert type="error" showIcon title={formError} className="login-alert" />}

          <Form.Item
            label="Name"
            name="name"
            validateStatus={nameError ? 'error' : undefined}
            help={nameError ?? undefined}
            rules={[
              { required: true, whitespace: true, message: 'Enter a name.' },
              { max: 100, message: 'Name must be at most 100 characters.' },
            ]}
          >
            <Input maxLength={100} />
          </Form.Item>

          <Form.Item
            label="Scopes"
            name="scopes"
            validateStatus={scopesError ? 'error' : undefined}
            help={scopesError ?? undefined}
            rules={[
              {
                validator: (_rule, value: string[] | undefined) =>
                  value && value.length > 0
                    ? Promise.resolve()
                    : Promise.reject(new Error('Select at least one scope.')),
              },
            ]}
          >
            <Checkbox.Group options={availableScopes} />
          </Form.Item>

          <Form.Item
            label="Business line"
            name="business_line_id"
            validateStatus={businessLineError ? 'error' : undefined}
            help={businessLineError ?? undefined}
          >
            <Select
              options={[
                { value: '', label: 'All business lines' },
                ...activeLines.map((line) => ({ value: line.id, label: line.name })),
              ]}
            />
          </Form.Item>

          <Form.Item
            label="Expires at"
            name="expires_at"
            validateStatus={expiresError ? 'error' : undefined}
            help={expiresError ?? undefined}
          >
            <Input type="datetime-local" />
          </Form.Item>

          <Form.Item className="form-actions">
            <Space>
              <Button onClick={() => setCreateOpen(false)} disabled={submitting}>
                Cancel
              </Button>
              <Button type="primary" htmlType="submit" loading={submitting} disabled={submitting}>
                Create
              </Button>
            </Space>
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="API key created"
        open={createdSecret !== null}
        onCancel={closeSecretModal}
        footer={
          <Button type="primary" onClick={closeSecretModal}>
            Done
          </Button>
        }
        destroyOnHidden
        width={560}
      >
        {createdSecret && (
          <>
            <Alert
              type="warning"
              showIcon
              title="Copy this secret now"
              description="The secret is shown only once. After you close this window you will not be able to see it again."
              className="login-alert"
            />
            <Paragraph>
              <Text strong>{createdSecret.key.name}</Text>
              <br />
              <Text code>{createdSecret.key.key_prefix}</Text>
            </Paragraph>
            <Form layout="vertical">
              <Form.Item label="Secret">
                <Space.Compact className="full-width">
                  <Input readOnly value={createdSecret.secret} aria-label="API key secret" />
                  <Button onClick={() => void handleCopySecret()}>
                    {copied ? 'Copied' : 'Copy'}
                  </Button>
                </Space.Compact>
              </Form.Item>
            </Form>
          </>
        )}
      </Modal>
    </>
  );
}
