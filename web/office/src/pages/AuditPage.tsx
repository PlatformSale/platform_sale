import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { Alert, Button, Card, Empty, Table, Tag, Typography, type TableProps } from 'antd';

import { listAuditEntries, type AuditChanges, type AuditEntry } from '../api/audit';
import { useAuth } from '../auth/AuthProvider';
import { isUnauthorizedError } from '../lib/apiErrors';
import { displayText, formatDateTime } from '../lib/format';

const { Title, Text } = Typography;

const ENTITY_LABELS: Record<string, string> = {
  company: 'Company',
  user: 'User',
  business_line: 'Business line',
  customer: 'Customer',
  bank_account: 'Bank account',
  api_key: 'API key',
};

const ACTOR_LABELS: Record<string, string> = {
  user: 'User',
  api_key: 'API key',
  job: 'Job',
  system: 'System',
};

const ACTION_LABELS: Record<string, string> = {
  'company.created': 'Company created',
  'company.state_changed': 'Company state changed',
  'user.created': 'User created',
  'user.state_changed': 'User state changed',
  'business_line.created': 'Business line created',
  'business_line.updated': 'Business line updated',
  'business_line.state_changed': 'Business line state changed',
  'customer.created': 'Customer created',
  'customer.updated': 'Customer updated',
  'customer.state_changed': 'Customer state changed',
  'customer.archived': 'Customer archived',
  'bank_account.created': 'Bank account created',
  'bank_account.updated': 'Bank account updated',
  'bank_account.closed': 'Bank account closed',
  'api_key.created': 'API key created',
  'api_key.revoked': 'API key revoked',
};

function shortId(id: string): string {
  return id.length > 8 ? `${id.slice(0, 8)}…` : id;
}

function actorText(entry: AuditEntry): string {
  if (entry.actor_label) {
    return entry.actor_label;
  }

  const typeLabel = ACTOR_LABELS[entry.actor_type] ?? entry.actor_type;
  if (entry.actor_id) {
    return `${typeLabel} ${shortId(entry.actor_id)}`;
  }
  return typeLabel;
}

function renderEntity(entry: AuditEntry) {
  const label = ENTITY_LABELS[entry.entity_type] ?? entry.entity_type;
  const text = `${label} ${shortId(entry.entity_id)}`;

  if (entry.entity_type === 'customer') {
    return <Link to={`/customers/${encodeURIComponent(entry.entity_id)}`}>{text}</Link>;
  }

  return <span>{text}</span>;
}

function formatChangeValue(value: unknown): string {
  if (value === null || value === undefined || value === '') {
    return '—';
  }
  if (typeof value === 'object') {
    try {
      return JSON.stringify(value);
    } catch {
      return '…';
    }
  }
  return String(value);
}

function isChangePair(value: unknown): value is [unknown, unknown] {
  return Array.isArray(value) && value.length === 2;
}

function changeText(value: unknown): string {
  if (isChangePair(value)) {
    return `${formatChangeValue(value[0])} → ${formatChangeValue(value[1])}`;
  }
  return formatChangeValue(value);
}

function renderChanges(changes: AuditChanges) {
  const fields = Object.entries(changes);
  if (fields.length === 0) {
    return <Text type="secondary">—</Text>;
  }

  return (
    <div className="audit-changes">
      {fields.map(([field, value]) => {
        const text = changeText(value);
        return (
          <div key={field} className="audit-change-line">
            <Text code>{field}</Text>
            <Text type="secondary">
              <span className="audit-change-value" title={text}>
                {text}
              </span>
            </Text>
          </div>
        );
      })}
    </div>
  );
}

export function AuditPage() {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  const [entries, setEntries] = useState<AuditEntry[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [reloadNonce, setReloadNonce] = useState(0);

  useEffect(() => {
    let active = true;
    const offset = (page - 1) * pageSize;
    setLoading(true);
    setError(null);

    listAuditEntries({ limit: pageSize, offset })
      .then((response) => {
        if (!active) {
          return;
        }
        setEntries(response.entries);
        setTotal(response.total);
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
        setError('Unable to load audit events right now. Please try again.');
      })
      .finally(() => {
        if (active) {
          setLoading(false);
        }
      });

    return () => {
      active = false;
    };
  }, [page, pageSize, reloadNonce, navigate, signOut]);

  const reload = () => setReloadNonce((value) => value + 1);

  const columns: TableProps<AuditEntry>['columns'] = [
    {
      title: 'Time',
      dataIndex: 'created_at',
      key: 'created_at',
      render: (createdAt: string) => formatDateTime(createdAt),
    },
    {
      title: 'Actor',
      key: 'actor',
      render: (_value: unknown, record) => displayText(actorText(record)),
    },
    {
      title: 'Entity',
      key: 'entity',
      render: (_value: unknown, record) => renderEntity(record),
    },
    {
      title: 'Action',
      dataIndex: 'action',
      key: 'action',
      render: (action: string) => <Tag color="blue">{ACTION_LABELS[action] ?? action}</Tag>,
    },
    {
      title: 'Changes',
      dataIndex: 'changes',
      key: 'changes',
      render: (changes: AuditChanges) => renderChanges(changes),
    },
  ];

  return (
    <>
      <div className="page-header">
        <div>
          <Title level={2} className="page-title">
            Audit log
          </Title>
          <Text type="secondary">All events across all entities</Text>
        </div>
      </div>

      {error ? (
        <Alert
          type="error"
          showIcon
          title={error}
          action={
            <Button size="small" onClick={reload}>
              Retry
            </Button>
          }
        />
      ) : !loading && entries.length === 0 ? (
        <Card>
          <Empty className="empty-state" image={Empty.PRESENTED_IMAGE_SIMPLE} description="No audit events yet." />
        </Card>
      ) : (
        <Card>
          <Table<AuditEntry>
            rowKey="id"
            columns={columns}
            dataSource={entries}
            loading={loading}
            pagination={{
              current: page,
              pageSize,
              total,
              showSizeChanger: true,
              pageSizeOptions: ['20', '50', '100'],
              showTotal: (count) => `${count} events`,
              onChange: (nextPage, nextPageSize) => {
                if (nextPageSize !== pageSize) {
                  setPageSize(nextPageSize);
                  setPage(1);
                  return;
                }
                setPage(nextPage);
              },
            }}
          />
        </Card>
      )}
    </>
  );
}
