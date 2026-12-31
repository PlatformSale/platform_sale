import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router';
import { Alert, Button, Drawer, Form, Input, Segmented, Space } from 'antd';

import { ApiError } from '../api/client';
import {
  updateCustomer,
  type Customer,
  type CustomerKind,
  type UpdateCustomerPayload,
} from '../api/customers';
import { useAuth } from '../auth/AuthProvider';
import { isUnauthorizedError } from '../lib/apiErrors';

interface EditCustomerDrawerProps {
  open: boolean;
  customer: Customer;
  onClose: () => void;
  onUpdated: (updated?: Customer) => void;
}

interface CustomerFormValues {
  name?: string;
  email?: string;
  tax_id?: string;
  legal_name?: string;
  legal_name_short?: string;
  registration_number?: string;
  country_code?: string;
  first_name?: string;
  last_name?: string;
  middle_name?: string;
  birth_date?: string;
}

function clean(value: string | undefined): string {
  return (value ?? '').trim();
}

function initialValues(customer: Customer): CustomerFormValues {
  return {
    name: customer.name,
    email: customer.email,
    tax_id: customer.tax_id,
    legal_name: customer.company?.legal_name,
    legal_name_short: customer.company?.legal_name_short,
    registration_number: customer.company?.registration_number,
    country_code: customer.company?.country_code,
    first_name: customer.individual?.first_name,
    last_name: customer.individual?.last_name,
    middle_name: customer.individual?.middle_name,
    birth_date: customer.individual?.birth_date ?? undefined,
  };
}

function EditCustomerForm({
  customer,
  onClose,
  onUpdated,
}: {
  customer: Customer;
  onClose: () => void;
  onUpdated: (updated?: Customer) => void;
}) {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  const [form] = Form.useForm<CustomerFormValues>();
  const kind: CustomerKind = customer.kind;
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  useEffect(() => {
    form.setFieldsValue(initialValues(customer));
  }, [customer, form]);

  const handleSubmit = async (values: CustomerFormValues) => {
    const payload: UpdateCustomerPayload = {
      name: clean(values.name),
      email: clean(values.email),
      tax_id: clean(values.tax_id),
      expected_updated_at: customer.updated_at,
      ...(kind === 'company'
        ? {
            company: {
              legal_name: clean(values.legal_name),
              legal_name_short: clean(values.legal_name_short),
              registration_number: clean(values.registration_number),
              country_code: clean(values.country_code).toUpperCase(),
            },
          }
        : {
            individual: {
              first_name: clean(values.first_name),
              last_name: clean(values.last_name),
              middle_name: clean(values.middle_name),
              birth_date: clean(values.birth_date) || null,
            },
          }),
    };

    setSubmitting(true);
    setFormError(null);
    try {
      const response = await updateCustomer(customer.id, payload);
      form.resetFields();
      onClose();
      onUpdated(response.customer);
    } catch (err) {
      if (isUnauthorizedError(err)) {
        signOut();
        navigate('/login', { replace: true });
        return;
      }

      if (err instanceof ApiError) {
        switch (err.code) {
          case 'email_taken':
            form.setFields([{ name: 'email', errors: ['This email is already used by another customer.'] }]);
            return;
          case 'tax_id_taken':
            form.setFields([{ name: 'tax_id', errors: ['This tax ID is already used by another customer.'] }]);
            return;
          case 'invalid_email':
            form.setFields([{ name: 'email', errors: ['Enter a valid email address.'] }]);
            return;
          case 'invalid_tax_id':
            form.setFields([{ name: 'tax_id', errors: ['Enter a valid tax ID.'] }]);
            return;
          case 'invalid_country_code':
            form.setFields([{ name: 'country_code', errors: ['Enter a 2-letter country code.'] }]);
            return;
          case 'invalid_name':
            setFormError('Enter valid customer name details.');
            return;
          case 'archived':
            setFormError('Restore the customer to edit it.');
            return;
          case 'conflict':
            setFormError('The customer was changed by another user. The latest data has been loaded.');
            onUpdated();
            return;
          default:
            setFormError(
              err.status >= 500
                ? 'Unable to update the customer right now. Please try again.'
                : 'This request could not be completed. Check the form and try again.',
            );
            return;
        }
      }

      setFormError('Unable to update the customer right now. Please try again.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Form<CustomerFormValues>
      form={form}
      layout="vertical"
      initialValues={initialValues(customer)}
      onFinish={(values) => void handleSubmit(values)}
    >
      {formError && <Alert type="error" showIcon title={formError} className="login-alert" />}

      <Form.Item label="Kind">
        <Segmented
          disabled
          value={kind}
          options={[
            { label: 'Company', value: 'company' },
            { label: 'Individual', value: 'individual' },
          ]}
        />
      </Form.Item>

      <Form.Item label="Name" name="name" rules={[{ max: 255, message: 'Name must be at most 255 characters.' }]}>
        <Input maxLength={255} placeholder="Display name (optional)" />
      </Form.Item>

      <Form.Item
        label="Email"
        name="email"
        rules={[
          { type: 'email', message: 'Enter a valid email address.' },
          { max: 255, message: 'Email must be at most 255 characters.' },
        ]}
      >
        <Input maxLength={255} placeholder="billing@company.com" />
      </Form.Item>

      <Form.Item
        label="Tax ID"
        name="tax_id"
        rules={[{ max: 64, message: 'Tax ID must be at most 64 characters.' }]}
      >
        <Input maxLength={64} />
      </Form.Item>

      {kind === 'company' ? (
        <>
          <Form.Item
            label="Legal name"
            name="legal_name"
            rules={[
              { required: true, whitespace: true, message: 'Enter a legal name.' },
              { max: 255, message: 'Legal name must be at most 255 characters.' },
            ]}
          >
            <Input maxLength={255} />
          </Form.Item>
          <Form.Item
            label="Short legal name"
            name="legal_name_short"
            rules={[{ max: 255, message: 'Short legal name must be at most 255 characters.' }]}
          >
            <Input maxLength={255} />
          </Form.Item>
          <Form.Item
            label="Registration number"
            name="registration_number"
            rules={[{ max: 64, message: 'Registration number must be at most 64 characters.' }]}
          >
            <Input maxLength={64} />
          </Form.Item>
          <Form.Item
            label="Country code"
            name="country_code"
            rules={[
              {
                pattern: /^[A-Za-z]{2}$/,
                message: 'Enter a 2-letter country code.',
              },
            ]}
          >
            <Input maxLength={2} placeholder="US" />
          </Form.Item>
        </>
      ) : (
        <>
          <Form.Item
            label="First name"
            name="first_name"
            rules={[
              { required: true, whitespace: true, message: 'Enter a first name.' },
              { max: 255, message: 'First name must be at most 255 characters.' },
            ]}
          >
            <Input maxLength={255} />
          </Form.Item>
          <Form.Item
            label="Last name"
            name="last_name"
            rules={[
              { required: true, whitespace: true, message: 'Enter a last name.' },
              { max: 255, message: 'Last name must be at most 255 characters.' },
            ]}
          >
            <Input maxLength={255} />
          </Form.Item>
          <Form.Item
            label="Middle name"
            name="middle_name"
            rules={[{ max: 255, message: 'Middle name must be at most 255 characters.' }]}
          >
            <Input maxLength={255} />
          </Form.Item>
          <Form.Item label="Birth date" name="birth_date">
            <Input type="date" />
          </Form.Item>
        </>
      )}

      <Form.Item className="form-actions">
        <Space>
          <Button onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button type="primary" htmlType="submit" loading={submitting} disabled={submitting}>
            Save
          </Button>
        </Space>
      </Form.Item>
    </Form>
  );
}

export function EditCustomerDrawer({ open, customer, onClose, onUpdated }: EditCustomerDrawerProps) {
  return (
    <Drawer title="Edit customer" size={560} open={open} onClose={onClose} destroyOnHidden>
      {open && <EditCustomerForm customer={customer} onClose={onClose} onUpdated={onUpdated} />}
    </Drawer>
  );
}
