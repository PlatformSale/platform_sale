import { useState } from 'react';
import { Alert, Button, Drawer, Form, Space } from 'antd';

import { createCustomer, type CreateCustomerPayload, type CustomerKind } from '../api/customers';
import {
  buildCustomerDetailsPayload,
  clean,
  CustomerFormFields,
  mapCustomerFormError,
  type CustomerFormValues,
} from './customerForm';

interface CreateCustomerDrawerProps {
  open: boolean;
  businessLineId: string;
  onClose: () => void;
  onCreated: () => void;
}

function CreateCustomerForm({
  businessLineId,
  onClose,
  onCreated,
}: {
  businessLineId: string;
  onClose: () => void;
  onCreated: () => void;
}) {
  const [form] = Form.useForm<CustomerFormValues>();
  const kind = Form.useWatch<CustomerKind>('kind', form) ?? 'company';
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const handleSubmit = async (values: CustomerFormValues) => {
    const selectedKind: CustomerKind = values.kind ?? 'company';
    const payload: CreateCustomerPayload = {
      business_line_id: businessLineId,
      kind: selectedKind,
      name: clean(values.name),
      email: clean(values.email),
      tax_id: clean(values.tax_id),
      ...buildCustomerDetailsPayload(values, selectedKind),
    };

    setSubmitting(true);
    setFormError(null);
    try {
      await createCustomer(payload);
      form.resetFields();
      onClose();
      onCreated();
    } catch (err) {
      const result = mapCustomerFormError(err, 'create');
      if (result.fields) {
        form.setFields(result.fields);
        return;
      }
      if (result.message) {
        setFormError(result.message);
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Form<CustomerFormValues>
      form={form}
      layout="vertical"
      initialValues={{ kind: 'company' }}
      onFinish={(values) => void handleSubmit(values)}
    >
      {formError && <Alert type="error" showIcon title={formError} className="login-alert" />}

      <CustomerFormFields kind={kind} kindEditable />

      <Form.Item className="form-actions">
        <Space>
          <Button onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button
            type="primary"
            htmlType="submit"
            loading={submitting}
            disabled={submitting || !businessLineId}
          >
            Create
          </Button>
        </Space>
      </Form.Item>
    </Form>
  );
}

export function CreateCustomerDrawer({
  open,
  businessLineId,
  onClose,
  onCreated,
}: CreateCustomerDrawerProps) {
  return (
    <Drawer
      title="Create customer"
      size={560}
      open={open}
      onClose={onClose}
      destroyOnHidden
    >
      {open && (
        <CreateCustomerForm businessLineId={businessLineId} onClose={onClose} onCreated={onCreated} />
      )}
    </Drawer>
  );
}
