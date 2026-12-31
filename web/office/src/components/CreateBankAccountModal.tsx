import { useState } from 'react';
import { useNavigate } from 'react-router';
import { Alert, Button, Form, Input, Modal, Space } from 'antd';

import { ApiError } from '../api/client';
import {
  createBankAccount,
  updateBankAccount,
  type BankAccount,
  type CreateBankAccountPayload,
} from '../api/customers';
import { useAuth } from '../auth/AuthProvider';
import { isUnauthorizedError } from '../lib/apiErrors';

interface BankAccountModalProps {
  open: boolean;
  customerId: string;
  account?: BankAccount;
  onClose: () => void;
  onSaved: (account: BankAccount) => void;
  onConflict: (message: string) => void;
}

interface BankAccountFormValues {
  label?: string;
  bank_name?: string;
  bank_identifier?: string;
  account_number?: string;
  iban?: string;
  correspondent_account?: string;
  currency_code?: string;
}

function clean(value: string | undefined): string {
  return (value ?? '').trim();
}

function initialValues(account?: BankAccount): BankAccountFormValues {
  if (!account) {
    return {};
  }

  return {
    label: account.label,
    bank_name: account.bank_name,
    bank_identifier: account.bank_identifier,
    account_number: account.account_number,
    iban: account.iban,
    correspondent_account: account.correspondent_account,
    currency_code: account.currency_code,
  };
}

function BankAccountForm({
  customerId,
  account,
  onClose,
  onSaved,
  onConflict,
}: {
  customerId: string;
  account?: BankAccount;
  onClose: () => void;
  onSaved: (account: BankAccount) => void;
  onConflict: (message: string) => void;
}) {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  const [form] = Form.useForm<BankAccountFormValues>();
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const isEdit = account !== undefined;

  const handleSubmit = async (values: BankAccountFormValues) => {
    const payload: CreateBankAccountPayload = {
      label: clean(values.label),
      bank_name: clean(values.bank_name),
      bank_identifier: clean(values.bank_identifier),
      account_number: clean(values.account_number),
      iban: clean(values.iban).toUpperCase(),
      correspondent_account: clean(values.correspondent_account),
      currency_code: clean(values.currency_code).toUpperCase(),
    };

    setSubmitting(true);
    setFormError(null);
    try {
      const response = isEdit
        ? await updateBankAccount(customerId, account.id, {
            ...payload,
            expected_updated_at: account.updated_at,
          })
        : await createBankAccount(customerId, payload);
      form.resetFields();
      onClose();
      onSaved(response.bank_account);
    } catch (err) {
      if (isUnauthorizedError(err)) {
        signOut();
        navigate('/login', { replace: true });
        return;
      }

      if (isEdit && err instanceof ApiError) {
        if (err.code === 'conflict') {
          onClose();
          onConflict('The bank account was changed by another user. The list has been reloaded.');
          return;
        }

        if (err.code === 'invalid_bank_account_state') {
          onClose();
          onConflict('The bank account state changed. The list has been reloaded.');
          return;
        }

        if (err.status === 404) {
          onClose();
          onConflict('The bank account could not be found. The list has been reloaded.');
          return;
        }
      }

      if (err instanceof ApiError && err.code === 'archived') {
        setFormError('The customer is archived. Restore the customer to edit bank accounts.');
        return;
      }

      if (err instanceof ApiError && err.code === 'invalid_currency_code') {
        form.setFields([{ name: 'currency_code', errors: ['Enter a 3-letter currency code.'] }]);
        return;
      }

      if (err instanceof ApiError && err.code === 'invalid_bank_account') {
        setFormError('Enter valid bank account details.');
        return;
      }

      if (err instanceof ApiError && err.status >= 500) {
        setFormError(
          isEdit
            ? 'Unable to update the bank account right now. Please try again.'
            : 'Unable to add the bank account right now. Please try again.',
        );
        return;
      }

      setFormError(
        isEdit
          ? 'Unable to update the bank account. Check the form and try again.'
          : 'Unable to add the bank account. Check the form and try again.',
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Form<BankAccountFormValues>
      form={form}
      layout="vertical"
      initialValues={initialValues(account)}
      onFinish={(values) => void handleSubmit(values)}
    >
      {formError && <Alert type="error" showIcon title={formError} className="login-alert" />}

      <Form.Item label="Label" name="label" rules={[{ max: 100, message: 'Label must be at most 100 characters.' }]}>
        <Input maxLength={100} placeholder="Operating account (optional)" />
      </Form.Item>

      <Form.Item
        label="Bank name"
        name="bank_name"
        rules={[
          { required: true, whitespace: true, message: 'Enter a bank name.' },
          { max: 255, message: 'Bank name must be at most 255 characters.' },
        ]}
      >
        <Input maxLength={255} />
      </Form.Item>

      <Form.Item
        label="Bank identifier"
        name="bank_identifier"
        rules={[{ max: 32, message: 'Bank identifier must be at most 32 characters.' }]}
      >
        <Input maxLength={32} />
      </Form.Item>

      <Form.Item
        label="Account number"
        name="account_number"
        rules={[
          { required: true, whitespace: true, message: 'Enter an account number.' },
          { max: 64, message: 'Account number must be at most 64 characters.' },
        ]}
      >
        <Input maxLength={64} />
      </Form.Item>

      <Form.Item label="IBAN" name="iban" rules={[{ max: 34, message: 'IBAN must be at most 34 characters.' }]}>
        <Input maxLength={34} />
      </Form.Item>

      <Form.Item
        label="Correspondent account"
        name="correspondent_account"
        rules={[{ max: 64, message: 'Correspondent account must be at most 64 characters.' }]}
      >
        <Input maxLength={64} />
      </Form.Item>

      <Form.Item
        label="Currency code"
        name="currency_code"
        rules={[
          { required: true, whitespace: true, message: 'Enter a currency code.' },
          { pattern: /^[A-Za-z]{3}$/, message: 'Enter a 3-letter currency code.' },
        ]}
      >
        <Input maxLength={3} placeholder="USD" />
      </Form.Item>

      <Form.Item className="form-actions">
        <Space>
          <Button onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button type="primary" htmlType="submit" loading={submitting} disabled={submitting}>
            {isEdit ? 'Save' : 'Add'}
          </Button>
        </Space>
      </Form.Item>
    </Form>
  );
}

export function BankAccountModal({ open, customerId, account, onClose, onSaved, onConflict }: BankAccountModalProps) {
  const isEdit = account !== undefined;

  return (
    <Modal
      title={isEdit ? 'Edit bank account' : 'Add bank account'}
      open={open}
      onCancel={onClose}
      footer={null}
      destroyOnHidden
      width={520}
    >
      {open && (
        <BankAccountForm
          customerId={customerId}
          account={account}
          onClose={onClose}
          onSaved={onSaved}
          onConflict={onConflict}
        />
      )}
    </Modal>
  );
}

