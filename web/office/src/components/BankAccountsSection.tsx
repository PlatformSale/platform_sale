import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router';
import { Alert, Button, Card, Empty, Popconfirm, Space, Table, Tag, Typography, type TableProps } from 'antd';

import { ApiError } from '../api/client';
import {
  closeBankAccount,
  listBankAccounts,
  type BankAccount,
} from '../api/customers';
import { useAuth } from '../auth/AuthProvider';
import { BankAccountModal } from './CreateBankAccountModal';
import { isUnauthorizedError } from '../lib/apiErrors';
import { displayText, formatDateTime } from '../lib/format';

const { Title } = Typography;

const STATE_LABELS: Record<BankAccount['state'], string> = {
  active: 'Active',
  closed: 'Closed',
};

export function BankAccountsSection({ customerId, customerArchived = false }: { customerId: string; customerArchived?: boolean }) {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  const [accounts, setAccounts] = useState<BankAccount[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [reloadNonce, setReloadNonce] = useState(0);
  const [modalOpen, setModalOpen] = useState(false);
  const [editingAccount, setEditingAccount] = useState<BankAccount | null>(null);
  const [closingId, setClosingId] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError(null);

    listBankAccounts(customerId)
      .then((response) => {
        if (!active) {
          return;
        }
        setAccounts(response.bank_accounts);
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
        setError('Unable to load bank accounts right now. Please try again.');
      })
      .finally(() => {
        if (active) {
          setLoading(false);
        }
      });

    return () => {
      active = false;
    };
  }, [customerId, reloadNonce, navigate, signOut]);

  const reload = () => setReloadNonce((value) => value + 1);

  const handleCreated = (account: BankAccount) => {
    setAccounts((current) => [...current, account]);
    setError(null);
    setActionError(null);
  };

  const handleUpdated = (account: BankAccount) => {
    setAccounts((current) => current.map((item) => (item.id === account.id ? account : item)));
    setError(null);
    setActionError(null);
  };

  const handleEditConflict = (message: string) => {
    setActionError(message);
    reload();
  };

  const handleClose = async (account: BankAccount) => {
    setClosingId(account.id);
    setActionError(null);
    try {
      const response = await closeBankAccount(customerId, account.id);
      setAccounts((current) =>
        current.map((item) => (item.id === account.id ? response.bank_account : item)),
      );
    } catch (err) {
      if (isUnauthorizedError(err)) {
        signOut();
        navigate('/login', { replace: true });
        return;
      }

      if (err instanceof ApiError && err.code === 'bank_account_state_conflict') {
        setActionError('The bank account state changed. The list has been reloaded.');
        reload();
        return;
      }

      if (err instanceof ApiError && err.code === 'archived') {
        setActionError('The customer is archived. Restore the customer to edit bank accounts.');
        return;
      }

      if (err instanceof ApiError && err.status === 404) {
        setActionError('The bank account could not be found.');
        return;
      }

      setActionError('Unable to close the bank account right now. Please try again.');
    } finally {
      setClosingId(null);
    }
  };

  const columns: TableProps<BankAccount>['columns'] = [
    {
      title: 'Label',
      dataIndex: 'label',
      key: 'label',
      render: (label: string) => displayText(label),
    },
    {
      title: 'Bank',
      dataIndex: 'bank_name',
      key: 'bank_name',
      render: (bankName: string) => displayText(bankName),
    },
    {
      title: 'Account number',
      dataIndex: 'account_number',
      key: 'account_number',
      render: (accountNumber: string) => displayText(accountNumber),
    },
    {
      title: 'IBAN',
      dataIndex: 'iban',
      key: 'iban',
      render: (iban: string) => displayText(iban),
    },
    {
      title: 'Currency',
      dataIndex: 'currency_code',
      key: 'currency_code',
      render: (currency: string) => displayText(currency),
    },
    {
      title: 'State',
      dataIndex: 'state',
      key: 'state',
      render: (state: BankAccount['state']) => (
        <Tag color={state === 'active' ? 'green' : 'default'}>{STATE_LABELS[state] ?? state}</Tag>
      ),
    },
    {
      title: 'Valid from',
      dataIndex: 'valid_from',
      key: 'valid_from',
      render: (validFrom: string) => formatDateTime(validFrom),
    },
    {
      title: 'Valid to',
      dataIndex: 'valid_to',
      key: 'valid_to',
      render: (validTo: string | null) => formatDateTime(validTo),
    },
    {
      title: 'Actions',
      key: 'actions',
      render: (_value, record) =>
        !customerArchived && record.state === 'active' ? (
          <Space>
            <Button aria-label="Edit" size="small" onClick={() => setEditingAccount(record)}>
              Edit
            </Button>
            <Popconfirm
              title="Close this bank account?"
              okText="Close"
              cancelText="Cancel"
              onConfirm={() => void handleClose(record)}
            >
              <Button aria-label="Close" size="small" danger loading={closingId === record.id}>
                Close
              </Button>
            </Popconfirm>
          </Space>
        ) : (
          '—'
        ),
    },
  ];

  return (
    <Card className="section-card">
      <div className="section-header">
        <Title level={4} className="section-title">
          Bank accounts
        </Title>
        {!customerArchived && (
          <Button type="primary" onClick={() => setModalOpen(true)}>
            Add account
          </Button>
        )}
      </div>

      {actionError && (
        <Alert type="error" showIcon title={actionError} className="page-alert" />
      )}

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
      ) : !loading && accounts.length === 0 ? (
        <Empty
          className="empty-state"
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description="No bank accounts yet."
        />
      ) : (
        <Table<BankAccount>
          rowKey="id"
          columns={columns}
          dataSource={accounts}
          loading={loading}
          pagination={false}
        />
      )}

      <BankAccountModal
        open={modalOpen}
        customerId={customerId}
        onClose={() => setModalOpen(false)}
        onSaved={handleCreated}
        onConflict={handleEditConflict}
      />

      <BankAccountModal
        open={editingAccount !== null}
        customerId={customerId}
        account={editingAccount ?? undefined}
        onClose={() => setEditingAccount(null)}
        onSaved={handleUpdated}
        onConflict={handleEditConflict}
      />
    </Card>
  );
}
