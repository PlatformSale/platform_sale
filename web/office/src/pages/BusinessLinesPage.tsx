import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router';
import {
  Alert,
  Button,
  Card,
  Empty,
  Form,
  Input,
  Modal,
  Popconfirm,
  Space,
  Spin,
  Table,
  Tag,
  Typography,
  type TableProps,
} from 'antd';

import {
  createBusinessLine,
  transitionBusinessLineState,
  updateBusinessLine,
  type BusinessLine,
} from '../api/businessLines';
import { ApiError } from '../api/client';
import { useAuth } from '../auth/AuthProvider';
import { useBusinessLine } from '../business/BusinessLineProvider';
import { isUnauthorizedError } from '../lib/apiErrors';
import { formatDateTime } from '../lib/format';

const { Title, Text } = Typography;

const STATE_LABELS: Record<BusinessLine['state'], string> = {
  active: 'Active',
  archived: 'Archived',
};

type NameModalState = { mode: 'create' } | { mode: 'edit'; line: BusinessLine } | null;

interface BusinessLineNameValues {
  name: string;
}

export function BusinessLinesPage() {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  const { lines, activeLines, loading, error, reload } = useBusinessLine();
  const [nameForm] = Form.useForm<BusinessLineNameValues>();
  const [modalState, setModalState] = useState<NameModalState>(null);
  const [submitting, setSubmitting] = useState(false);
  const [nameError, setNameError] = useState<string | null>(null);
  const [modalError, setModalError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  useEffect(() => {
    if (!modalState) {
      return;
    }

    nameForm.resetFields();
    if (modalState.mode === 'edit') {
      nameForm.setFieldsValue({ name: modalState.line.name });
    }
    setNameError(null);
    setModalError(null);
  }, [modalState, nameForm]);

  const handleUnauthorized = () => {
    signOut();
    navigate('/login', { replace: true });
  };

  const handleNameSubmit = async (values: BusinessLineNameValues) => {
    if (!modalState) {
      return;
    }

    const name = values.name.trim();
    setSubmitting(true);
    setNameError(null);
    setModalError(null);
    setActionError(null);

    try {
      if (modalState.mode === 'create') {
        await createBusinessLine({ name });
      } else {
        await updateBusinessLine(modalState.line.id, {
          name,
          expected_updated_at: modalState.line.updated_at,
        });
      }
      setModalState(null);
      await reload();
    } catch (err) {
      if (isUnauthorizedError(err)) {
        handleUnauthorized();
        return;
      }

      if (err instanceof ApiError) {
        switch (err.code) {
          case 'business_line_name_taken':
            setNameError('An active business line with this name already exists.');
            return;
          case 'invalid_name':
            setNameError('Enter a valid name.');
            return;
          case 'conflict':
            setModalState(null);
            setActionError('The business line was changed by another user. The list has been reloaded.');
            await reload();
            return;
          case 'not_found':
            setModalState(null);
            setActionError('The business line was not found. The list has been reloaded.');
            await reload();
            return;
          default:
            setModalError(
              err.status >= 500
                ? 'Unable to save the business line right now. Please try again.'
                : 'This request could not be completed. Check the form and try again.',
            );
            return;
        }
      }

      setModalError('Unable to save the business line right now. Please try again.');
    } finally {
      setSubmitting(false);
    }
  };

  const handleTransition = async (line: BusinessLine) => {
    const targetState = line.state === 'active' ? 'archived' : 'active';
    setBusyId(line.id);
    setActionError(null);

    try {
      await transitionBusinessLineState(line.id, targetState);
      await reload();
    } catch (err) {
      if (isUnauthorizedError(err)) {
        handleUnauthorized();
        return;
      }

      if (err instanceof ApiError) {
        switch (err.code) {
          case 'last_active_business_line':
            setActionError('At least one active business line is required.');
            await reload();
            return;
          case 'state_conflict':
            setActionError('The business line state changed. The list has been reloaded.');
            await reload();
            return;
          case 'business_line_name_taken':
            setActionError('An active business line with this name already exists. The list has been reloaded.');
            await reload();
            return;
          case 'not_found':
            setActionError('The business line was not found. The list has been reloaded.');
            await reload();
            return;
          default:
            setActionError('Unable to update the business line right now. Please try again.');
            return;
        }
      }

      setActionError('Unable to update the business line right now. Please try again.');
    } finally {
      setBusyId(null);
    }
  };

  const columns: TableProps<BusinessLine>['columns'] = [
    {
      title: 'Name',
      dataIndex: 'name',
      key: 'name',
    },
    {
      title: 'State',
      dataIndex: 'state',
      key: 'state',
      render: (state: BusinessLine['state']) => (
        <Tag color={state === 'active' ? 'green' : 'default'}>{STATE_LABELS[state] ?? state}</Tag>
      ),
    },
    {
      title: 'Created',
      dataIndex: 'created_at',
      key: 'created_at',
      render: (createdAt: string) => formatDateTime(createdAt),
    },
    {
      title: 'Updated',
      dataIndex: 'updated_at',
      key: 'updated_at',
      render: (updatedAt: string) => formatDateTime(updatedAt),
    },
    {
      title: 'Actions',
      key: 'actions',
      render: (_value: unknown, record) => {
        const isActive = record.state === 'active';
        const isLastActive = isActive && activeLines.length <= 1;
        const transitionLabel = isActive ? 'Archive' : 'Restore';

        return (
          <Space>
            <Button onClick={() => setModalState({ mode: 'edit', line: record })}>Rename</Button>
            <Popconfirm
              title={isActive ? 'Archive this business line?' : 'Restore this business line?'}
              okText={transitionLabel}
              cancelText="Cancel"
              onConfirm={() => void handleTransition(record)}
            >
              <Button
                danger={isActive}
                loading={busyId === record.id}
                disabled={isLastActive}
                title={isLastActive ? 'At least one active business line is required.' : undefined}
              >
                {transitionLabel}
              </Button>
            </Popconfirm>
          </Space>
        );
      },
    },
  ];

  const createButton = (
    <Button type="primary" onClick={() => setModalState({ mode: 'create' })}>
      New business line
    </Button>
  );

  if (loading && lines.length === 0) {
    return <Spin />;
  }

  return (
    <>
      <div className="page-header">
        <div>
          <Title level={2} className="page-title">
            Business Lines
          </Title>
          <Text type="secondary">Manage the company's business lines</Text>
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
            <Button size="small" onClick={() => void reload()}>
              Retry
            </Button>
          }
        />
      )}

      {actionError && <Alert type="error" showIcon title={actionError} className="page-alert" />}

      {!error && !loading && lines.length === 0 ? (
        <Card>
          <Empty
            className="empty-state"
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description="No business lines yet."
          >
            {createButton}
          </Empty>
        </Card>
      ) : (
        <Card>
          <Table<BusinessLine>
            rowKey="id"
            columns={columns}
            dataSource={lines}
            loading={loading}
            pagination={false}
          />
        </Card>
      )}

      <Modal
        title={modalState?.mode === 'edit' ? 'Rename business line' : 'New business line'}
        open={modalState !== null}
        onCancel={() => setModalState(null)}
        footer={null}
        destroyOnHidden
      >
        <Form<BusinessLineNameValues>
          form={nameForm}
          layout="vertical"
          onFinish={(values) => void handleNameSubmit(values)}
        >
          {modalError && <Alert type="error" showIcon title={modalError} className="login-alert" />}

          <Form.Item
            label="Name"
            name="name"
            validateStatus={nameError ? 'error' : undefined}
            help={nameError ?? undefined}
            rules={[
              { required: true, whitespace: true, message: 'Enter a name.' },
              { max: 255, message: 'Name must be at most 255 characters.' },
            ]}
          >
            <Input maxLength={255} />
          </Form.Item>

          <Form.Item className="form-actions">
            <Space>
              <Button onClick={() => setModalState(null)} disabled={submitting}>
                Cancel
              </Button>
              <Button type="primary" htmlType="submit" loading={submitting} disabled={submitting}>
                {modalState?.mode === 'edit' ? 'Save' : 'Create'}
              </Button>
            </Space>
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
}
