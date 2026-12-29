import { apiRequest } from './client';
import { OFFICE_API_PREFIX } from './officePaths';

export type CustomerKind = 'company' | 'individual';
export type CustomerState = 'active' | 'archived';
export type BankAccountState = 'active' | 'closed';

export interface CompanyDetails {
  legal_name: string;
  legal_name_short: string;
  registration_number: string;
  country_code: string;
}

export interface IndividualDetails {
  first_name: string;
  last_name: string;
  middle_name: string;
  birth_date: string | null;
}

export interface Customer {
  id: string;
  business_line_id: string;
  kind: CustomerKind;
  name: string;
  email: string;
  tax_id: string;
  state: CustomerState;
  created_at: string;
  updated_at: string;
  company?: CompanyDetails;
  individual?: IndividualDetails;
}

export interface BankAccount {
  id: string;
  customer_id: string;
  label: string;
  bank_name: string;
  bank_identifier: string;
  account_number: string;
  iban: string;
  correspondent_account: string;
  currency_code: string;
  state: BankAccountState;
  valid_from: string;
  valid_to: string | null;
  created_at: string;
  updated_at: string;
}

export interface CustomerListParams {
  businessLineId: string;
  limit?: number;
  offset?: number;
}

export interface CustomerListResponse {
  customers: Customer[];
  total: number;
  limit: number;
  offset: number;
}

export interface CreateCompanyDetailsPayload {
  legal_name: string;
  legal_name_short: string;
  registration_number: string;
  country_code: string;
}

export interface CreateIndividualDetailsPayload {
  first_name: string;
  last_name: string;
  middle_name: string;
  birth_date: string | null;
}

export interface CreateCustomerPayload {
  business_line_id: string;
  kind: CustomerKind;
  name: string;
  email: string;
  tax_id: string;
  company?: CreateCompanyDetailsPayload;
  individual?: CreateIndividualDetailsPayload;
}

export interface UpdateCompanyDetailsPayload {
  legal_name?: string;
  legal_name_short?: string;
  registration_number?: string;
  country_code?: string;
}

export interface UpdateIndividualDetailsPayload {
  first_name?: string;
  last_name?: string;
  middle_name?: string;
  birth_date?: string | null;
}

export interface UpdateCustomerPayload {
  name?: string;
  email?: string;
  tax_id?: string;
  expected_updated_at?: string;
  company?: UpdateCompanyDetailsPayload;
  individual?: UpdateIndividualDetailsPayload;
}

export interface CustomerResponse {
  customer: Customer;
}

export interface TransitionCustomerStatePayload {
  state: CustomerState;
}

export interface BankAccountListResponse {
  bank_accounts: BankAccount[];
}

export interface CreateBankAccountPayload {
  label: string;
  bank_name: string;
  bank_identifier: string;
  account_number: string;
  iban: string;
  correspondent_account: string;
  currency_code: string;
}

export interface UpdateBankAccountPayload {
  label?: string;
  bank_name?: string;
  bank_identifier?: string;
  account_number?: string;
  iban?: string;
  correspondent_account?: string;
  currency_code?: string;
  expected_updated_at?: string;
}

export interface BankAccountResponse {
  bank_account: BankAccount;
}

export async function listCustomers({
  businessLineId,
  limit,
  offset,
}: CustomerListParams): Promise<CustomerListResponse> {
  const query = new URLSearchParams();
  query.set('business_line_id', businessLineId);
  if (limit !== undefined) {
    query.set('limit', String(limit));
  }
  if (offset !== undefined) {
    query.set('offset', String(offset));
  }

  return apiRequest<CustomerListResponse>(`${OFFICE_API_PREFIX}/customers?${query.toString()}`);
}

export async function createCustomer(payload: CreateCustomerPayload): Promise<CustomerResponse> {
  return apiRequest<CustomerResponse>(`${OFFICE_API_PREFIX}/customers`, {
    method: 'POST',
    body: payload,
  });
}

export async function updateCustomer(id: string, payload: UpdateCustomerPayload): Promise<CustomerResponse> {
  return apiRequest<CustomerResponse>(`${OFFICE_API_PREFIX}/customers/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: payload,
  });
}

export async function getCustomer(id: string): Promise<CustomerResponse> {
  return apiRequest<CustomerResponse>(`${OFFICE_API_PREFIX}/customers/${encodeURIComponent(id)}`);
}

export async function transitionCustomerState(id: string, state: CustomerState): Promise<CustomerResponse> {
  return apiRequest<CustomerResponse>(`${OFFICE_API_PREFIX}/customers/${encodeURIComponent(id)}/state`, {
    method: 'PATCH',
    body: { state } satisfies TransitionCustomerStatePayload,
  });
}

export async function listBankAccounts(customerId: string): Promise<BankAccountListResponse> {
  return apiRequest<BankAccountListResponse>(
    `${OFFICE_API_PREFIX}/customers/${encodeURIComponent(customerId)}/bank-accounts`,
  );
}

export async function createBankAccount(
  customerId: string,
  payload: CreateBankAccountPayload,
): Promise<BankAccountResponse> {
  return apiRequest<BankAccountResponse>(
    `${OFFICE_API_PREFIX}/customers/${encodeURIComponent(customerId)}/bank-accounts`,
    {
      method: 'POST',
      body: payload,
    },
  );
}

export async function updateBankAccount(
  customerId: string,
  accountId: string,
  payload: UpdateBankAccountPayload,
): Promise<BankAccountResponse> {
  return apiRequest<BankAccountResponse>(
    `${OFFICE_API_PREFIX}/customers/${encodeURIComponent(customerId)}/bank-accounts/${encodeURIComponent(accountId)}`,
    {
      method: 'PATCH',
      body: payload,
    },
  );
}

export async function closeBankAccount(customerId: string, accountId: string): Promise<BankAccountResponse> {
  return apiRequest<BankAccountResponse>(
    `${OFFICE_API_PREFIX}/customers/${encodeURIComponent(customerId)}/bank-accounts/${encodeURIComponent(accountId)}/close`,
    { method: 'POST' },
  );
}
