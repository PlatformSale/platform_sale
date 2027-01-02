import { useEffect, useState } from 'react';
import { Alert, Button, Drawer, Form, Space } from 'antd';

import {
  updateCustomer,
  type Customer,
  type CustomerKind,
  type UpdateCustomerPayload,
} from '../api/customers';
import {
  buildCustomerDetailsPayload,
  clean,
  CustomerFormFields,
  customerFormInitialValues,
  mapCustomerFormError,
  type CustomerFormValues,
} from './customerForm';

interface EditCustomerDrawerProps {
  open: boolean;
  customer: Customer;
  onClose: () => void;
  onUpdated: (updated?: Customer) => void;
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
  const [form] = Form.useForm<CustomerFormValues>();
  const kind: CustomerKind = customer.kind;
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  useEffect(() => {
    form.setFieldsValue(customerFormInitialValues(customer));
  }, [customer, form]);

  const handleSubmit = async (values: CustomerFormValues) => {
    const payload: UpdateCustomerPayload = {
      name: clean(values.name),
      email: clean(values.email),
      tax_id: clean(values.tax_id),
      expected_updated_at: customer.updated_at,
      ...buildCustomerDetailsPayload(values, kind),
    };

    setSubmitting(true);
    setFormError(null);
    try {
      const response = await updateCustomer(customer.id, payload);
      form.resetFields();
      onClose();
      onUpdated(response.customer);
    } catch (err) {
      const result = mapCustomerFormError(err, 'update');
      if (result.fields) {
        form.setFields(result.fields);
        return;
      }
      if (result.message) {
        setFormError(result.message);
      }
      if (result.reload) {
        onUpdated();
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Form<CustomerFormValues>
      form={form}
      layout="vertical"
      initialValues={customerFormInitialValues(customer)}
      onFinish={(values) => void handleSubmit(values)}
    >
      {formError && <Alert type="error" showIcon title={formError} className="login-alert" />}

      <CustomerFormFields kind={kind} />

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
