import { Form, Input, Segmented } from 'antd';

import { ApiError } from '../api/client';
import type { CreateCustomerPayload, Customer, CustomerKind } from '../api/customers';

export interface CustomerFormValues {
  kind?: CustomerKind;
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

export type CustomerFormField = 'email' | 'tax_id' | 'country_code';

export interface CustomerFormErrorResult {
  fields?: { name: CustomerFormField; errors: string[] }[];
  message?: string;
  reload?: boolean;
}

export function clean(value: string | undefined): string {
  return (value ?? '').trim();
}

export function customerFormInitialValues(customer: Customer): CustomerFormValues {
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

export function buildCustomerDetailsPayload(
  values: CustomerFormValues,
  kind: CustomerKind,
): Pick<CreateCustomerPayload, 'company' | 'individual'> {
  if (kind === 'company') {
    return {
      company: {
        legal_name: clean(values.legal_name),
        legal_name_short: clean(values.legal_name_short),
        registration_number: clean(values.registration_number),
        country_code: clean(values.country_code).toUpperCase(),
      },
    };
  }

  return {
    individual: {
      first_name: clean(values.first_name),
      last_name: clean(values.last_name),
      middle_name: clean(values.middle_name),
      birth_date: clean(values.birth_date) || null,
    },
  };
}

export function mapCustomerFormError(err: unknown, action: 'create' | 'update'): CustomerFormErrorResult {
  const verb = action === 'create' ? 'create' : 'update';

  if (!(err instanceof ApiError)) {
    return { message: `Unable to ${verb} the customer right now. Please try again.` };
  }

  switch (err.code) {
    case 'email_taken':
      return { fields: [{ name: 'email', errors: ['This email is already used by another customer.'] }] };
    case 'tax_id_taken':
      return { fields: [{ name: 'tax_id', errors: ['This tax ID is already used by another customer.'] }] };
    case 'invalid_email':
      return { fields: [{ name: 'email', errors: ['Enter a valid email address.'] }] };
    case 'invalid_tax_id':
      return { fields: [{ name: 'tax_id', errors: ['Enter a valid tax ID.'] }] };
    case 'invalid_country_code':
      return { fields: [{ name: 'country_code', errors: ['Enter a 2-letter country code.'] }] };
    case 'invalid_name':
      return { message: 'Enter valid customer name details.' };
    case 'archived':
      if (action === 'update') {
        return { message: 'Restore the customer to edit it.' };
      }
      break;
    case 'conflict':
      if (action === 'update') {
        return {
          message: 'The customer was changed by another user. The latest data has been loaded.',
          reload: true,
        };
      }
      break;
  }

  return {
    message:
      err.status >= 500
        ? `Unable to ${verb} the customer right now. Please try again.`
        : 'This request could not be completed. Check the form and try again.',
  };
}

export function CustomerFormFields({
  kind,
  kindEditable = false,
}: {
  kind: CustomerKind;
  kindEditable?: boolean;
}) {
  const kindOptions = [
    { label: 'Company', value: 'company' },
    { label: 'Individual', value: 'individual' },
  ];

  return (
    <>
      {kindEditable ? (
        <Form.Item label="Kind" name="kind">
          <Segmented options={kindOptions} />
        </Form.Item>
      ) : (
        <Form.Item label="Kind">
          <Segmented disabled value={kind} options={kindOptions} />
        </Form.Item>
      )}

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
    </>
  );
}
