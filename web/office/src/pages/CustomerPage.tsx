import { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Popconfirm,
  Result,
  Space,
  Spin,
  Tag,
  Tooltip,
  Typography,
} from 'antd';

import { ApiError } from '../api/client';
import {
  getCustomer,
  transitionCustomerState,
  type Customer,
} from '../api/customers';
import { useAuth } from '../auth/AuthProvider';
import { useBusinessLine } from '../business/BusinessLineProvider';
import { BankAccountsSection } from '../components/BankAccountsSection';
import { EditCustomerDrawer } from '../components/EditCustomerDrawer';
import { isUnauthorizedError } from '../lib/apiErrors';
import { displayText, formatDateTime } from '../lib/format';

const { Title } = Typography;

const KIND_LABELS: Record<Customer['kind'], string> = {
  company: 'Company',
  individual: 'Individual',
};

const STATE_LABELS: Record<Customer['state'], string> = {
  active: 'Active',
  archived: 'Archived',
};

function customerDisplayName(customer: Customer): string {
  if (customer.name.trim() !== '') {
    return customer.name;
  }

  if (customer.company && customer.company.legal_name.trim() !== '') {
    return customer.company.legal_name;
  }

  if (customer.individual) {
    const parts = [
      customer.individual.first_name,
      customer.individual.middle_name,
      customer.individual.last_name,
    ].filter((part) => part.trim() !== '');
    if (parts.length > 0) {
      return parts.join(' ');
    }
  }

  return 'Unnamed customer';
}

export function CustomerPage() {
  const { customerId } = useParams<{ customerId: string }>();
  const navigate = useNavigate();
  const { signOut } = useAuth();
  const { lines } = useBusinessLine();
  const [customer, setCustomer] = useState<Customer | null>(null);
  const [loading, setLoading] = useState(true);
  const [notFound, setNotFound] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [reloadNonce, setReloadNonce] = useState(0);
  const [actionError, setActionError] = useState<string | null>(null);
  const [transitioning, setTransitioning] = useState(false);
  const [editOpen, setEditOpen] = useState(false);

  useEffect(() => {
    if (!customerId) {
      setNotFound(true);
      setLoading(false);
      return;
    }

    let active = true;
    setLoading(true);
    setError(null);
    setNotFound(false);

    getCustomer(customerId)
      .then((response) => {
        if (!active) {
          return;
        }
        setCustomer(response.customer);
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
        if (err instanceof ApiError && err.status === 404) {
          setNotFound(true);
          return;
        }
        setError('Unable to load the customer right now. Please try again.');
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
  const handleUpdated = (updated?: Customer) => {
    if (updated) {
      setCustomer(updated);
      return;
    }

    reload();
  };

  const handleTransition = async () => {
    if (!customer) {
      return;
    }

    const targetState = customer.state === 'active' ? 'archived' : 'active';
    setTransitioning(true);
    setActionError(null);
    try {
      const response = await transitionCustomerState(customer.id, targetState);
      setCustomer(response.customer);
    } catch (err) {
      if (isUnauthorizedError(err)) {
        signOut();
        navigate('/login', { replace: true });
        return;
      }
      if (err instanceof ApiError && err.code === 'state_conflict') {
        setActionError('The customer state changed. The customer has been reloaded.');
        setReloadNonce((value) => value + 1);
        return;
      }
      if (err instanceof ApiError && err.status === 404) {
        setNotFound(true);
        return;
      }
      setActionError('Unable to update the customer state right now. Please try again.');
    } finally {
      setTransitioning(false);
    }
  };

  if (loading && !customer && !notFound) {
    return <Spin />;
  }

  if (notFound) {
    return (
      <Result
        status="404"
        title="Customer not found"
        subTitle="This customer may have been removed or does not exist."
        extra={
          <Link to="/customers">
            <Button type="primary">Back to customers</Button>
          </Link>
        }
      />
    );
  }

  if (error || !customer) {
    return (
      <Card>
        <Alert
          type="error"
          showIcon
          title={error ?? 'Unable to load the customer right now. Please try again.'}
          className="page-alert"
          action={
            <Button size="small" onClick={() => setReloadNonce((value) => value + 1)}>
              Retry
            </Button>
          }
        />
      </Card>
    );
  }

  const businessLine = lines.find((line) => line.id === customer.business_line_id);
  const businessLineValue = businessLine ? businessLine.name : customer.business_line_id;
  const isCompany = customer.kind === 'company';
  const isActive = customer.state === 'active';
  const transitionLabel = isActive ? 'Archive' : 'Restore';
  const transitionTitle = isActive ? 'Archive this customer?' : 'Restore this customer?';

  const baseItems = [
    { key: 'email', label: 'Email', children: displayText(customer.email) },
    { key: 'tax_id', label: 'Tax ID', children: displayText(customer.tax_id) },
    { key: 'business_line', label: 'Business line', children: businessLineValue },
    { key: 'created_at', label: 'Created', children: formatDateTime(customer.created_at) },
    { key: 'updated_at', label: 'Updated', children: formatDateTime(customer.updated_at) },
  ];

  const companyItems = [
    { key: 'legal_name', label: 'Legal name', children: displayText(customer.company?.legal_name) },
    {
      key: 'legal_name_short',
      label: 'Short legal name',
      children: displayText(customer.company?.legal_name_short),
    },
    {
      key: 'registration_number',
      label: 'Registration number',
      children: displayText(customer.company?.registration_number),
    },
    { key: 'country_code', label: 'Country code', children: displayText(customer.company?.country_code) },
  ];

  const individualItems = [
    { key: 'first_name', label: 'First name', children: displayText(customer.individual?.first_name) },
    { key: 'last_name', label: 'Last name', children: displayText(customer.individual?.last_name) },
    { key: 'middle_name', label: 'Middle name', children: displayText(customer.individual?.middle_name) },
    { key: 'birth_date', label: 'Birth date', children: displayText(customer.individual?.birth_date) },
  ];

  return (
    <>
      <div className="detail-header">
        <div>
          <Link to="/customers" className="back-link">
            ← Back to customers
          </Link>
          <div className="detail-title-row">
            <Title level={2} className="page-title">
              {customerDisplayName(customer)}
            </Title>
            <Tag color={isCompany ? 'blue' : 'purple'}>{KIND_LABELS[customer.kind] ?? customer.kind}</Tag>
            <Tag color={isActive ? 'green' : 'default'}>{STATE_LABELS[customer.state] ?? customer.state}</Tag>
          </div>
        </div>
        <Space>
          <Tooltip title={isActive ? undefined : 'Restore the customer to edit it'}>
            <span>
              <Button disabled={!isActive} onClick={() => setEditOpen(true)}>
                Edit
              </Button>
            </span>
          </Tooltip>
          <Popconfirm
            title={transitionTitle}
            okText={transitionLabel}
            cancelText="Cancel"
            onConfirm={() => void handleTransition()}
          >
            <Button aria-label={transitionLabel} danger={isActive} loading={transitioning}>
              {transitionLabel}
            </Button>
          </Popconfirm>
        </Space>
      </div>

      {actionError && <Alert type="error" showIcon title={actionError} className="page-alert" />}

      {!isActive && (
        <Alert
          type="warning"
          showIcon
          title="This customer is archived and read-only. Restore the customer to edit it."
          className="page-alert"
        />
      )}

      <Card>
        <Descriptions column={2} items={baseItems} />
      </Card>

      <div className="detail-details-list">
        <Card>
          <Descriptions
            title={isCompany ? 'Company details' : 'Individual details'}
            column={2}
            bordered
            items={isCompany ? companyItems : individualItems}
          />
        </Card>
      </div>

      <BankAccountsSection customerId={customer.id} customerArchived={!isActive} />

      <EditCustomerDrawer
        open={editOpen}
        customer={customer}
        onClose={() => setEditOpen(false)}
        onUpdated={handleUpdated}
      />
    </>
  );
}
