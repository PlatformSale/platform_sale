import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { Alert, Button, Card, Empty, Spin, Table, Tag, Typography, type TableProps } from 'antd';

import type { BusinessLine } from '../api/businessLines';
import { listCustomers, type Customer } from '../api/customers';
import { useAuth } from '../auth/AuthProvider';
import { useBusinessLine } from '../business/BusinessLineProvider';
import { CreateCustomerDrawer } from '../components/CreateCustomerDrawer';
import { isUnauthorizedError } from '../lib/apiErrors';
import { displayText, formatDateTime } from '../lib/format';

const { Title, Text } = Typography;

const KIND_LABELS: Record<Customer['kind'], string> = {
  company: 'Company',
  individual: 'Individual',
};

const STATE_LABELS: Record<Customer['state'], string> = {
  active: 'Active',
  archived: 'Archived',
};

export function CustomersPage() {
  const { selectedLine, loading, error, reload } = useBusinessLine();

  if (loading) {
    return <Spin />;
  }

  if (!selectedLine) {
    return (
      <Card>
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
        <Empty
          className="empty-state"
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description="Select a business line to view its customers."
        >
          <Button type="primary" disabled>
            Create customer
          </Button>
        </Empty>
      </Card>
    );
  }

  return <CustomersList key={selectedLine.id} businessLine={selectedLine} />;
}

function CustomersList({ businessLine }: { businessLine: BusinessLine }) {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  const [customers, setCustomers] = useState<Customer[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [reloadNonce, setReloadNonce] = useState(0);
  const [drawerOpen, setDrawerOpen] = useState(false);

  useEffect(() => {
    let active = true;
    const offset = (page - 1) * pageSize;
    setLoading(true);
    setError(null);

    listCustomers({ businessLineId: businessLine.id, limit: pageSize, offset })
      .then((response) => {
        if (!active) {
          return;
        }
        setCustomers(response.customers);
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
        setError('Unable to load customers right now. Please try again.');
      })
      .finally(() => {
        if (active) {
          setLoading(false);
        }
      });

    return () => {
      active = false;
    };
  }, [businessLine.id, page, pageSize, reloadNonce, navigate, signOut]);

  const reload = () => setReloadNonce((value) => value + 1);

  const handleCreated = () => {
    setPage(1);
    reload();
  };

  const columns: TableProps<Customer>['columns'] = [
    {
      title: 'Name',
      dataIndex: 'name',
      key: 'name',
      render: (_value: string, record) => (
        <Link to={`/customers/${encodeURIComponent(record.id)}`}>
          {record.name.trim() !== '' ? record.name : 'Unnamed customer'}
        </Link>
      ),
    },
    {
      title: 'Kind',
      dataIndex: 'kind',
      key: 'kind',
      render: (kind: Customer['kind']) => (
        <Tag color={kind === 'company' ? 'blue' : 'purple'}>{KIND_LABELS[kind] ?? kind}</Tag>
      ),
    },
    {
      title: 'Email',
      dataIndex: 'email',
      key: 'email',
      render: (email: string) => displayText(email),
    },
    {
      title: 'Tax ID',
      dataIndex: 'tax_id',
      key: 'tax_id',
      render: (taxId: string) => displayText(taxId),
    },
    {
      title: 'State',
      dataIndex: 'state',
      key: 'state',
      render: (state: Customer['state']) => (
        <Tag color={state === 'active' ? 'green' : 'default'}>{STATE_LABELS[state] ?? state}</Tag>
      ),
    },
    {
      title: 'Created',
      dataIndex: 'created_at',
      key: 'created_at',
      render: (createdAt: string) => formatDateTime(createdAt),
    },
  ];

  const createButton = (
    <Button type="primary" onClick={() => setDrawerOpen(true)}>
      Create customer
    </Button>
  );

  const showHeaderCreate = error !== null || customers.length > 0;

  return (
    <>
      <div className="page-header">
        <div>
          <Title level={2} className="page-title">
            Customers
          </Title>
          <Text type="secondary">{businessLine.name}</Text>
        </div>
        {showHeaderCreate && createButton}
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
      ) : !loading && customers.length === 0 ? (
        <Card>
          <Empty
            className="empty-state"
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description="No customers in this business line yet."
          >
            {createButton}
          </Empty>
        </Card>
      ) : (
        <Card>
          <Table<Customer>
            rowKey="id"
            columns={columns}
            dataSource={customers}
            loading={loading}
            pagination={{
              current: page,
              pageSize,
              total,
              showSizeChanger: true,
              pageSizeOptions: ['20', '50', '100'],
              showTotal: (count) => `${count} customers`,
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

      <CreateCustomerDrawer
        open={drawerOpen}
        businessLineId={businessLine.id}
        onClose={() => setDrawerOpen(false)}
        onCreated={handleCreated}
      />
    </>
  );
}
