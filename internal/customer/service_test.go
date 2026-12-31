package customer_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/customer"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
)

type fakeRepository struct {
	createdCustomer             *customer.Customer
	createCustomerErr           error
	updatedCustomer             *customer.Customer
	updateErr                   error
	byID                        *customer.Customer
	byIDErr                     error
	lastGetID                   uuid.UUID
	lastGetScope                access.Scope
	list                        []customer.Customer
	listErr                     error
	count                       int64
	countErr                    error
	updated                     *customer.Customer
	updateStateErr              error
	lastUpdateID                uuid.UUID
	lastUpdateExpected          *time.Time
	lastUpdateCompany           uuid.UUID
	lastFrom                    customer.State
	lastTo                      customer.State
	lastUpdated                 time.Time
	createdAccount              *customer.BankAccount
	createAccountErr            error
	accountByID                 *customer.BankAccount
	accountByIDErr              error
	accounts                    []customer.BankAccount
	accountsErr                 error
	closedAccount               *customer.BankAccount
	closeErr                    error
	lastCloseValidTo            time.Time
	updateAccountErr            error
	lastUpdateAccount           *customer.BankAccount
	lastUpdateAccountExpected   *time.Time
	closedByCustomer            []customer.BankAccount
	closeActiveByCustomerErr    error
	lastCloseActiveCompanyID    uuid.UUID
	lastCloseActiveCustomerID   uuid.UUID
	lastCloseActiveClosedAt     time.Time
	closeActiveBankAccountsCall int
}

func (f *fakeRepository) Create(_ context.Context, c *customer.Customer) (*customer.Customer, error) {
	if f.createCustomerErr != nil {
		return nil, f.createCustomerErr
	}

	created := *c
	created.ID = uuid.New()
	f.createdCustomer = &created
	return &created, nil
}

func (f *fakeRepository) Update(_ context.Context, c *customer.Customer, expectedUpdatedAt *time.Time) (*customer.Customer, error) {
	f.lastUpdateExpected = expectedUpdatedAt
	if f.updateErr != nil {
		return nil, f.updateErr
	}

	updated := *c
	f.updatedCustomer = &updated
	return &updated, nil
}

func (f *fakeRepository) GetByID(_ context.Context, id uuid.UUID, scope access.Scope) (*customer.Customer, error) {
	f.lastGetID = id
	f.lastGetScope = scope
	if f.byIDErr != nil {
		return nil, f.byIDErr
	}

	return f.byID, nil
}

func (f *fakeRepository) ListByBusinessLine(_ context.Context, _, _ uuid.UUID, _, _ int) ([]customer.Customer, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}

	return f.list, nil
}

func (f *fakeRepository) CountByBusinessLine(_ context.Context, _, _ uuid.UUID) (int64, error) {
	if f.countErr != nil {
		return 0, f.countErr
	}

	return f.count, nil
}

func (f *fakeRepository) UpdateState(_ context.Context, id, companyID uuid.UUID, currentState, nextState customer.State, updatedAt time.Time) (*customer.Customer, error) {
	f.lastUpdateID = id
	f.lastUpdateCompany = companyID
	f.lastFrom = currentState
	f.lastTo = nextState
	f.lastUpdated = updatedAt
	if f.updateStateErr != nil {
		return nil, f.updateStateErr
	}

	return f.updated, nil
}

func (f *fakeRepository) CreateBankAccount(_ context.Context, _ uuid.UUID, a *customer.BankAccount) (*customer.BankAccount, error) {
	if f.createAccountErr != nil {
		return nil, f.createAccountErr
	}

	created := *a
	created.ID = uuid.New()
	f.createdAccount = &created
	return &created, nil
}

func (f *fakeRepository) GetBankAccountByID(_ context.Context, _, _, _ uuid.UUID) (*customer.BankAccount, error) {
	if f.accountByIDErr != nil {
		return nil, f.accountByIDErr
	}

	return f.accountByID, nil
}

func (f *fakeRepository) ListBankAccounts(_ context.Context, _, _ uuid.UUID) ([]customer.BankAccount, error) {
	if f.accountsErr != nil {
		return nil, f.accountsErr
	}

	return f.accounts, nil
}

func (f *fakeRepository) UpdateBankAccount(_ context.Context, _ uuid.UUID, a *customer.BankAccount, expectedUpdatedAt *time.Time) (*customer.BankAccount, error) {
	f.lastUpdateAccountExpected = expectedUpdatedAt
	if f.updateAccountErr != nil {
		return nil, f.updateAccountErr
	}

	updated := *a
	f.lastUpdateAccount = &updated
	return &updated, nil
}

func (f *fakeRepository) CloseBankAccount(_ context.Context, _, _, _ uuid.UUID, validTo time.Time) (*customer.BankAccount, error) {
	f.lastCloseValidTo = validTo
	if f.closeErr != nil {
		return nil, f.closeErr
	}

	return f.closedAccount, nil
}

func (f *fakeRepository) CloseActiveBankAccountsByCustomer(_ context.Context, companyID, customerID uuid.UUID, closedAt time.Time) ([]customer.BankAccount, error) {
	f.closeActiveBankAccountsCall++
	f.lastCloseActiveCompanyID = companyID
	f.lastCloseActiveCustomerID = customerID
	f.lastCloseActiveClosedAt = closedAt
	if f.closeActiveByCustomerErr != nil {
		return nil, f.closeActiveByCustomerErr
	}

	return f.closedByCustomer, nil
}

type fakeAuditRecorder struct {
	entries     []audit.Entry
	createErr   error
	createCalls int
}

func (f *fakeAuditRecorder) Create(_ context.Context, e *audit.Entry) (*audit.Entry, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}

	copied := *e
	f.entries = append(f.entries, copied)
	return &copied, nil
}

type fakeTransactor struct {
	repository *fakeRepository
	audit      *fakeAuditRecorder
	calls      int
	err        error
}

func (f *fakeTransactor) WithinTx(_ context.Context, fn func(repos customer.Repositories) error) error {
	f.calls++
	if f.err != nil {
		return f.err
	}

	return fn(customer.Repositories{
		Customers: f.repository,
		Audit:     f.audit,
	})
}

func newTestService(transactor *fakeTransactor, now func() time.Time) *customer.Service {
	return customer.NewService(transactor.repository, transactor, now)
}

func newTestTransactor(repository *fakeRepository) *fakeTransactor {
	if repository == nil {
		repository = &fakeRepository{}
	}

	return &fakeTransactor{
		repository: repository,
		audit:      &fakeAuditRecorder{},
	}
}

var testActor = audit.UserActor(uuid.New())

func stringPtr(value string) *string {
	return &value
}

func TestServiceCreateCompany(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	repository := &fakeRepository{}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	created, err := service.CreateCompany(context.Background(), testActor, customer.CreateCompanyInput{
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		Email:          "  BUYER@Example.com ",
		LegalName:      "Acme Ltd",
		LegalNameShort: "Acme",
	})
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, customer.KindCompany, created.Kind)
	assert.Equal(t, "Acme", created.Name)
	assert.Equal(t, "buyer@example.com", created.Email)
	assert.Equal(t, customer.StateActive, created.State)
	assert.Equal(t, fixedNow, created.CreatedAt)
	require.NotNil(t, repository.createdCustomer)
	assert.Equal(t, created, repository.createdCustomer)

	require.Len(t, transactor.audit.entries, 1)
	assert.Equal(t, audit.ActionCustomerCreated, transactor.audit.entries[0].Action)
	assert.Equal(t, audit.EntityTypeCustomer, transactor.audit.entries[0].EntityType)
	assert.Equal(t, created.ID, transactor.audit.entries[0].EntityID)
	assert.Equal(t, testActor, transactor.audit.entries[0].Actor)
}

func TestServiceCreateIndividual(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	created, err := service.CreateIndividual(context.Background(), testActor, customer.CreateIndividualInput{
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		FirstName:      "Ivan",
		LastName:       "Petrov",
	})
	require.NoError(t, err)

	assert.Equal(t, customer.KindIndividual, created.Kind)
	assert.Equal(t, "Ivan Petrov", created.Name)
	assert.Len(t, transactor.audit.entries, 1)
}

func TestServiceCreateValidationErrorDoesNotCallRepository(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	_, err := service.CreateCompany(context.Background(), testActor, customer.CreateCompanyInput{
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		LegalName:      "  ",
	})
	require.ErrorIs(t, err, customer.ErrInvalidName)
	assert.Nil(t, repository.createdCustomer)
	assert.Len(t, transactor.audit.entries, 0)
}

func TestServiceCreatePropagatesRepositoryError(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{createCustomerErr: customer.ErrEmailTaken}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	_, err := service.CreateCompany(context.Background(), testActor, customer.CreateCompanyInput{
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		LegalName:      "Acme",
		Email:          "buyer@example.com",
	})
	require.ErrorIs(t, err, customer.ErrEmailTaken)
	assert.Len(t, transactor.audit.entries, 0)
}

func TestServiceCreatePropagatesAuditError(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{}
	transactor := newTestTransactor(repository)
	transactor.audit.createErr = customer.ErrEmailTaken
	service := newTestService(transactor, nil)

	_, err := service.CreateCompany(context.Background(), testActor, customer.CreateCompanyInput{
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		LegalName:      "Acme",
	})
	require.ErrorIs(t, err, customer.ErrEmailTaken)
	assert.Equal(t, 1, transactor.audit.createCalls)
}

func TestServiceUpdateCompany(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	id := uuid.New()
	companyID := uuid.New()
	existing := &customer.Customer{
		ID:        id,
		CompanyID: companyID,
		Kind:      customer.KindCompany,
		Name:      "Old Name",
		Email:     "old@example.com",
		State:     customer.StateActive,
		UpdatedAt: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
		Company: &customer.CompanyDetails{
			LegalName: "Old Legal",
		},
	}
	repository := &fakeRepository{byID: existing}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	expectedUpdatedAt := existing.UpdatedAt
	updated, err := service.UpdateCompany(context.Background(), testActor, id, companyID, customer.UpdateCompanyInput{
		Email:             stringPtr("new@example.com"),
		LegalName:         stringPtr("New Legal"),
		CountryCode:       stringPtr("RU"),
		ExpectedUpdatedAt: &expectedUpdatedAt,
	})
	require.NoError(t, err)

	assert.Equal(t, "Old Name", updated.Name)
	assert.Equal(t, "new@example.com", updated.Email)
	assert.Equal(t, "RU", updated.Company.CountryCode)
	assert.Equal(t, fixedNow, updated.UpdatedAt)
	require.NotNil(t, repository.lastUpdateExpected)
	assert.Equal(t, expectedUpdatedAt, *repository.lastUpdateExpected)

	require.Len(t, transactor.audit.entries, 1)
	entry := transactor.audit.entries[0]
	assert.Equal(t, audit.ActionCustomerUpdated, entry.Action)
	assert.Contains(t, string(entry.Changes), `"email"`)
	assert.Contains(t, string(entry.Changes), `"old@example.com"`)
}

func TestServiceUpdateSkipsAuditWhenNothingChanged(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	companyID := uuid.New()
	existing := &customer.Customer{
		ID:        id,
		CompanyID: companyID,
		Kind:      customer.KindCompany,
		Name:      "Acme",
		Email:     "buyer@example.com",
		State:     customer.StateActive,
		Company: &customer.CompanyDetails{
			LegalName:   "Acme Ltd",
			CountryCode: "RU",
		},
	}
	repository := &fakeRepository{byID: existing}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	updated, err := service.UpdateCompany(context.Background(), testActor, id, companyID, customer.UpdateCompanyInput{
		Name:        stringPtr("Acme"),
		Email:       stringPtr("buyer@example.com"),
		LegalName:   stringPtr("Acme Ltd"),
		CountryCode: stringPtr("RU"),
	})
	require.NoError(t, err)
	assert.Equal(t, existing, updated)
	assert.Nil(t, repository.lastUpdateExpected)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceUpdateCompanyNoOpWithExpectedVersionChecksConflict(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	companyID := uuid.New()
	existing := &customer.Customer{
		ID:        id,
		CompanyID: companyID,
		Kind:      customer.KindCompany,
		Name:      "Acme",
		Email:     "buyer@example.com",
		State:     customer.StateActive,
		Company: &customer.CompanyDetails{
			LegalName:   "Acme Ltd",
			CountryCode: "RU",
		},
	}
	repository := &fakeRepository{byID: existing, updateErr: customer.ErrUpdateConflict}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	expected := existing.UpdatedAt
	_, err := service.UpdateCompany(context.Background(), testActor, id, companyID, customer.UpdateCompanyInput{
		Email:             stringPtr("buyer@example.com"),
		LegalName:         stringPtr("Acme Ltd"),
		ExpectedUpdatedAt: &expected,
	})
	require.ErrorIs(t, err, customer.ErrUpdateConflict)
	require.NotNil(t, repository.lastUpdateExpected)
	assert.Equal(t, expected, *repository.lastUpdateExpected)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceUpdateCompanyNoOpWithMatchingVersionSucceedsWithoutAudit(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	companyID := uuid.New()
	lastUpdated := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	existing := &customer.Customer{
		ID:        id,
		CompanyID: companyID,
		Kind:      customer.KindCompany,
		Name:      "Acme",
		Email:     "buyer@example.com",
		State:     customer.StateActive,
		UpdatedAt: lastUpdated,
		Company: &customer.CompanyDetails{
			LegalName: "Acme Ltd",
		},
	}
	repository := &fakeRepository{byID: existing}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	expected := lastUpdated
	updated, err := service.UpdateCompany(context.Background(), testActor, id, companyID, customer.UpdateCompanyInput{
		Email:             stringPtr("buyer@example.com"),
		ExpectedUpdatedAt: &expected,
	})
	require.NoError(t, err)
	assert.Equal(t, lastUpdated, updated.UpdatedAt)
	require.NotNil(t, repository.lastUpdateExpected)
	assert.Equal(t, expected, *repository.lastUpdateExpected)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceUpdateIndividual(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	companyID := uuid.New()
	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	existing := &customer.Customer{
		ID:        id,
		CompanyID: companyID,
		Kind:      customer.KindIndividual,
		Name:      "Ivan Petrov",
		State:     customer.StateActive,
		UpdatedAt: fixedNow,
		Individual: &customer.IndividualDetails{
			FirstName: "Ivan",
			LastName:  "Petrov",
		},
	}
	repository := &fakeRepository{byID: existing}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	updated, err := service.UpdateIndividual(context.Background(), testActor, id, companyID, customer.UpdateIndividualInput{
		LastName:          stringPtr("Sidorov"),
		ExpectedUpdatedAt: &fixedNow,
	})
	require.NoError(t, err)

	assert.Equal(t, "Ivan Petrov", updated.Name)
	assert.Equal(t, "Ivan", updated.Individual.FirstName)
	assert.Equal(t, "Sidorov", updated.Individual.LastName)
	require.NotNil(t, repository.lastUpdateExpected)
	assert.Equal(t, fixedNow, *repository.lastUpdateExpected)
	assert.Len(t, transactor.audit.entries, 1)
}

func TestServiceUpdatePropagatesNotFound(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{byIDErr: customer.ErrNotFound}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	_, err := service.UpdateCompany(context.Background(), testActor, uuid.New(), uuid.New(), customer.UpdateCompanyInput{
		LegalName: stringPtr("Acme"),
	})
	require.ErrorIs(t, err, customer.ErrNotFound)
	assert.Len(t, transactor.audit.entries, 0)
}

func TestServiceGetByID(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	companyID := uuid.New()
	expected := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme"}
	repository := &fakeRepository{byID: expected}
	service := newTestService(newTestTransactor(repository), nil)

	scope := access.Scope{CompanyID: companyID}
	found, err := service.GetByID(context.Background(), id, scope)
	require.NoError(t, err)
	assert.Equal(t, expected, found)
	assert.Equal(t, id, repository.lastGetID)
	assert.Equal(t, scope, repository.lastGetScope)
}

func TestServiceListByBusinessLine(t *testing.T) {
	t.Parallel()

	expected := []customer.Customer{{ID: uuid.New(), Name: "Acme"}}
	repository := &fakeRepository{list: expected}
	service := newTestService(newTestTransactor(repository), nil)

	customers, err := service.ListByBusinessLine(context.Background(), uuid.New(), uuid.New(), 10, 0)
	require.NoError(t, err)
	assert.Equal(t, expected, customers)
}

func TestServiceCountByBusinessLine(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{count: 42}
	service := newTestService(newTestTransactor(repository), nil)

	count, err := service.CountByBusinessLine(context.Background(), uuid.New(), uuid.New())
	require.NoError(t, err)
	assert.Equal(t, int64(42), count)
}

func TestServiceCountByBusinessLinePropagatesError(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{countErr: customer.ErrNotFound}
	service := newTestService(newTestTransactor(repository), nil)

	_, err := service.CountByBusinessLine(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, customer.ErrNotFound)
}

func TestServiceListByBusinessLineRejectsInvalidPagination(t *testing.T) {
	t.Parallel()

	service := newTestService(newTestTransactor(nil), nil)

	cases := []struct {
		limit  int
		offset int
	}{
		{limit: 0, offset: 0},
		{limit: -1, offset: 0},
		{limit: 10, offset: -1},
		{limit: math.MaxInt32 + 1, offset: 0},
		{limit: 10, offset: math.MaxInt32 + 1},
	}

	for _, tc := range cases {
		_, err := service.ListByBusinessLine(context.Background(), uuid.New(), uuid.New(), tc.limit, tc.offset)
		require.ErrorIs(t, err, customer.ErrInvalidPagination)
	}
}

func TestServiceTransitionStateArchived(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	id := uuid.New()
	companyID := uuid.New()
	existing := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateActive}
	updated := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateArchived, UpdatedAt: fixedNow}
	repository := &fakeRepository{byID: existing, updated: updated}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	result, err := service.TransitionState(context.Background(), testActor, id, companyID, customer.StateArchived)
	require.NoError(t, err)
	assert.Equal(t, updated, result)
	assert.Equal(t, id, repository.lastUpdateID)
	assert.Equal(t, companyID, repository.lastUpdateCompany)
	assert.Equal(t, customer.StateActive, repository.lastFrom)
	assert.Equal(t, customer.StateArchived, repository.lastTo)
	assert.Equal(t, fixedNow, repository.lastUpdated)

	require.Len(t, transactor.audit.entries, 1)
	entry := transactor.audit.entries[0]
	assert.Equal(t, audit.ActionCustomerArchived, entry.Action)
	assert.Contains(t, string(entry.Changes), `"state"`)
}

func TestServiceTransitionStateRestore(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	id := uuid.New()
	companyID := uuid.New()
	existing := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateArchived}
	updated := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateActive, UpdatedAt: fixedNow}
	repository := &fakeRepository{byID: existing, updated: updated}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	result, err := service.TransitionState(context.Background(), testActor, id, companyID, customer.StateActive)
	require.NoError(t, err)
	assert.Equal(t, updated, result)

	require.Len(t, transactor.audit.entries, 1)
	assert.Equal(t, audit.ActionCustomerStateChanged, transactor.audit.entries[0].Action)
}

func TestServiceTransitionStateRejectsInvalidTransition(t *testing.T) {
	t.Parallel()

	existing := &customer.Customer{ID: uuid.New(), State: customer.StateActive}
	repository := &fakeRepository{byID: existing}
	service := newTestService(newTestTransactor(repository), nil)

	_, err := service.TransitionState(context.Background(), testActor, existing.ID, uuid.New(), customer.StateActive)
	require.ErrorIs(t, err, customer.ErrInvalidTransition)
	assert.Equal(t, uuid.Nil, repository.lastUpdateID)
}

func TestServiceCreateBankAccount(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	customerID := uuid.New()
	repository := &fakeRepository{
		byID: &customer.Customer{ID: customerID, CompanyID: companyID},
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	created, err := service.CreateBankAccount(context.Background(), testActor, companyID, customerID, customer.CreateBankAccountInput{
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
	})
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, customerID, created.CustomerID)
	assert.Equal(t, customer.BankAccountStateActive, created.State)
	assert.Equal(t, fixedNow, created.ValidFrom)
	assert.Equal(t, fixedNow, created.CreatedAt)

	require.Len(t, transactor.audit.entries, 1)
	entry := transactor.audit.entries[0]
	assert.Equal(t, audit.ActionBankAccountCreated, entry.Action)
	assert.Equal(t, audit.EntityTypeBankAccount, entry.EntityType)
	assert.Equal(t, audit.EntityTypeCustomer, entry.RootEntityType)
	assert.Equal(t, customerID, entry.RootEntityID)
	assert.Equal(t, created.ID, entry.EntityID)
	assert.Equal(t, testActor, entry.Actor)
}

func TestServiceBankAccountRejectsForeignTenant(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	repository := &fakeRepository{byIDErr: customer.ErrNotFound}
	service := newTestService(newTestTransactor(repository), nil)

	_, err := service.CreateBankAccount(context.Background(), testActor, companyID, uuid.New(), customer.CreateBankAccountInput{
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
	})
	require.ErrorIs(t, err, customer.ErrNotFound)

	_, err = service.ListBankAccounts(context.Background(), companyID, uuid.New())
	require.ErrorIs(t, err, customer.ErrNotFound)
}

func TestServiceCloseBankAccount(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	id := uuid.New()
	companyID := uuid.New()
	customerID := uuid.New()
	existing := &customer.BankAccount{
		ID:            id,
		CustomerID:    customerID,
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
		State:         customer.BankAccountStateActive,
	}
	closed := &customer.BankAccount{
		ID:         id,
		CustomerID: customerID,
		State:      customer.BankAccountStateClosed,
		ValidTo:    fixedNow,
		UpdatedAt:  fixedNow,
	}
	repository := &fakeRepository{
		byID:          &customer.Customer{ID: customerID, CompanyID: companyID},
		accountByID:   existing,
		closedAccount: closed,
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	result, err := service.CloseBankAccount(context.Background(), testActor, companyID, id, customerID)
	require.NoError(t, err)
	assert.Equal(t, closed, result)
	assert.Equal(t, fixedNow, repository.lastCloseValidTo)

	require.Len(t, transactor.audit.entries, 1)
	entry := transactor.audit.entries[0]
	assert.Equal(t, audit.ActionBankAccountClosed, entry.Action)
	assert.Equal(t, audit.EntityTypeBankAccount, entry.EntityType)
	assert.Equal(t, customerID, entry.RootEntityID)
	assert.Equal(t, id, entry.EntityID)
}

func TestServiceCloseBankAccountRejectsClosed(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	customerID := uuid.New()
	existing := &customer.BankAccount{ID: uuid.New(), CustomerID: customerID, State: customer.BankAccountStateClosed}
	repository := &fakeRepository{
		byID:        &customer.Customer{ID: customerID, CompanyID: companyID},
		accountByID: existing,
	}
	service := newTestService(newTestTransactor(repository), nil)

	_, err := service.CloseBankAccount(context.Background(), testActor, companyID, existing.ID, customerID)
	require.ErrorIs(t, err, customer.ErrInvalidBankAccountTransition)
}

func TestServiceUpdateBankAccount(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	customerID := uuid.New()
	id := uuid.New()
	lastUpdated := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	existing := &customer.BankAccount{
		ID:            id,
		CustomerID:    customerID,
		Label:         "Main",
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
		State:         customer.BankAccountStateActive,
		UpdatedAt:     lastUpdated,
	}
	repository := &fakeRepository{
		byID:        &customer.Customer{ID: customerID, CompanyID: companyID},
		accountByID: existing,
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	label := "Updated label"
	currency := "usd"
	updated, err := service.UpdateBankAccount(context.Background(), testActor, companyID, id, customerID, customer.UpdateBankAccountInput{
		Label:             &label,
		CurrencyCode:      &currency,
		ExpectedUpdatedAt: &lastUpdated,
	})
	require.NoError(t, err)

	assert.Equal(t, "Updated label", updated.Label)
	assert.Equal(t, "Sberbank", updated.BankName)
	assert.Equal(t, "USD", updated.CurrencyCode)
	assert.Equal(t, fixedNow, updated.UpdatedAt)
	require.NotNil(t, repository.lastUpdateAccountExpected)
	assert.Equal(t, lastUpdated, *repository.lastUpdateAccountExpected)

	require.Len(t, transactor.audit.entries, 1)
	entry := transactor.audit.entries[0]
	assert.Equal(t, audit.ActionBankAccountUpdated, entry.Action)
	assert.Equal(t, audit.EntityTypeBankAccount, entry.EntityType)
	assert.Equal(t, customerID, entry.RootEntityID)
	assert.Equal(t, id, entry.EntityID)
	assert.Contains(t, string(entry.Changes), `"label"`)
	assert.Contains(t, string(entry.Changes), `"currency_code"`)
	assert.NotContains(t, string(entry.Changes), `"bank_name"`)
}

func TestServiceUpdateBankAccountWithoutExpectedVersion(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	customerID := uuid.New()
	id := uuid.New()
	existing := &customer.BankAccount{
		ID:            id,
		CustomerID:    customerID,
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
		State:         customer.BankAccountStateActive,
	}
	repository := &fakeRepository{
		byID:        &customer.Customer{ID: customerID, CompanyID: companyID},
		accountByID: existing,
	}
	service := newTestService(newTestTransactor(repository), nil)

	bankName := "Tinkoff"
	_, err := service.UpdateBankAccount(context.Background(), testActor, companyID, id, customerID, customer.UpdateBankAccountInput{
		BankName: &bankName,
	})
	require.NoError(t, err)
	assert.Nil(t, repository.lastUpdateAccountExpected)
}

func TestServiceUpdateBankAccountRejectsClosed(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	customerID := uuid.New()
	id := uuid.New()
	existing := &customer.BankAccount{
		ID:            id,
		CustomerID:    customerID,
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
		State:         customer.BankAccountStateClosed,
	}
	repository := &fakeRepository{
		byID:        &customer.Customer{ID: customerID, CompanyID: companyID},
		accountByID: existing,
	}
	service := newTestService(newTestTransactor(repository), nil)

	label := "Updated"
	_, err := service.UpdateBankAccount(context.Background(), testActor, companyID, id, customerID, customer.UpdateBankAccountInput{
		Label: &label,
	})
	require.ErrorIs(t, err, customer.ErrInvalidBankAccountState)
	assert.Nil(t, repository.lastUpdateAccount)
}

func TestServiceUpdateBankAccountSkipsUpdateWhenNothingChanged(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	customerID := uuid.New()
	id := uuid.New()
	lastUpdated := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	existing := &customer.BankAccount{
		ID:            id,
		CustomerID:    customerID,
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
		State:         customer.BankAccountStateActive,
		UpdatedAt:     lastUpdated,
	}
	repository := &fakeRepository{
		byID:        &customer.Customer{ID: customerID, CompanyID: companyID},
		accountByID: existing,
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return lastUpdated.Add(time.Hour) })

	bankName := "Sberbank"
	updated, err := service.UpdateBankAccount(context.Background(), testActor, companyID, id, customerID, customer.UpdateBankAccountInput{
		BankName: &bankName,
	})
	require.NoError(t, err)
	assert.Equal(t, lastUpdated, updated.UpdatedAt)
	assert.Nil(t, repository.lastUpdateAccount)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceUpdateBankAccountNoOpWithExpectedVersionChecksConflict(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	customerID := uuid.New()
	id := uuid.New()
	lastUpdated := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	existing := &customer.BankAccount{
		ID:            id,
		CustomerID:    customerID,
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
		State:         customer.BankAccountStateActive,
		UpdatedAt:     lastUpdated,
	}
	repository := &fakeRepository{
		byID:             &customer.Customer{ID: customerID, CompanyID: companyID},
		accountByID:      existing,
		updateAccountErr: customer.ErrBankAccountUpdateConflict,
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	expected := lastUpdated
	_, err := service.UpdateBankAccount(context.Background(), testActor, companyID, id, customerID, customer.UpdateBankAccountInput{
		BankName:          stringPtr("Sberbank"),
		ExpectedUpdatedAt: &expected,
	})
	require.ErrorIs(t, err, customer.ErrBankAccountUpdateConflict)
	require.NotNil(t, repository.lastUpdateAccountExpected)
	assert.Equal(t, expected, *repository.lastUpdateAccountExpected)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceUpdateBankAccountNoOpWithMatchingVersionSucceedsWithoutAudit(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	customerID := uuid.New()
	id := uuid.New()
	lastUpdated := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	existing := &customer.BankAccount{
		ID:            id,
		CustomerID:    customerID,
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
		State:         customer.BankAccountStateActive,
		UpdatedAt:     lastUpdated,
	}
	repository := &fakeRepository{
		byID:        &customer.Customer{ID: customerID, CompanyID: companyID},
		accountByID: existing,
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	expected := lastUpdated
	updated, err := service.UpdateBankAccount(context.Background(), testActor, companyID, id, customerID, customer.UpdateBankAccountInput{
		BankName:          stringPtr("Sberbank"),
		ExpectedUpdatedAt: &expected,
	})
	require.NoError(t, err)
	assert.Equal(t, lastUpdated, updated.UpdatedAt)
	require.NotNil(t, repository.lastUpdateAccountExpected)
	assert.Equal(t, expected, *repository.lastUpdateAccountExpected)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceUpdateBankAccountPropagatesRepositoryError(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	customerID := uuid.New()
	id := uuid.New()
	existing := &customer.BankAccount{
		ID:            id,
		CustomerID:    customerID,
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
		State:         customer.BankAccountStateActive,
	}
	repository := &fakeRepository{
		byID:             &customer.Customer{ID: customerID, CompanyID: companyID},
		accountByID:      existing,
		updateAccountErr: customer.ErrBankAccountUpdateConflict,
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	bankName := "Tinkoff"
	_, err := service.UpdateBankAccount(context.Background(), testActor, companyID, id, customerID, customer.UpdateBankAccountInput{
		BankName: &bankName,
	})
	require.ErrorIs(t, err, customer.ErrBankAccountUpdateConflict)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceUpdateCompanyRejectsArchived(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	customerID := uuid.New()
	repository := &fakeRepository{
		byID: &customer.Customer{
			ID:        customerID,
			CompanyID: companyID,
			Kind:      customer.KindCompany,
			Name:      "Acme",
			State:     customer.StateArchived,
			Company: &customer.CompanyDetails{
				LegalName: "Acme Ltd",
			},
		},
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	// No-op payload: the archived check must win over the no-op branch.
	_, err := service.UpdateCompany(context.Background(), testActor, customerID, companyID, customer.UpdateCompanyInput{
		Name:      stringPtr("Acme"),
		LegalName: stringPtr("Acme Ltd"),
	})
	require.ErrorIs(t, err, customer.ErrArchived)
	assert.Nil(t, repository.updatedCustomer)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceUpdateIndividualRejectsArchived(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	customerID := uuid.New()
	repository := &fakeRepository{
		byID: &customer.Customer{
			ID:        customerID,
			CompanyID: companyID,
			Kind:      customer.KindIndividual,
			Name:      "Ivan Petrov",
			State:     customer.StateArchived,
			Individual: &customer.IndividualDetails{
				FirstName: "Ivan",
				LastName:  "Petrov",
			},
		},
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, nil)

	// No-op payload: the archived check must win over the no-op branch.
	_, err := service.UpdateIndividual(context.Background(), testActor, customerID, companyID, customer.UpdateIndividualInput{
		FirstName: stringPtr("Ivan"),
		LastName:  stringPtr("Petrov"),
	})
	require.ErrorIs(t, err, customer.ErrArchived)
	assert.Nil(t, repository.updatedCustomer)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceBankAccountMutationsRejectArchived(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		call func(service *customer.Service) error
	}{
		{
			name: "create bank account",
			call: func(service *customer.Service) error {
				_, err := service.CreateBankAccount(context.Background(), testActor, uuid.New(), uuid.New(), customer.CreateBankAccountInput{
					BankName:      "Sberbank",
					AccountNumber: "40817810000000000000",
					CurrencyCode:  "RUB",
				})
				return err
			},
		},
		{
			name: "update bank account",
			call: func(service *customer.Service) error {
				label := "Updated"
				_, err := service.UpdateBankAccount(context.Background(), testActor, uuid.New(), uuid.New(), uuid.New(), customer.UpdateBankAccountInput{
					Label: &label,
				})
				return err
			},
		},
		{
			name: "close bank account",
			call: func(service *customer.Service) error {
				_, err := service.CloseBankAccount(context.Background(), testActor, uuid.New(), uuid.New(), uuid.New())
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			companyID := uuid.New()
			customerID := uuid.New()
			repository := &fakeRepository{
				byID: &customer.Customer{ID: customerID, CompanyID: companyID, Name: "Acme", State: customer.StateArchived},
			}
			transactor := newTestTransactor(repository)
			service := newTestService(transactor, nil)

			require.ErrorIs(t, tc.call(service), customer.ErrArchived)
			assert.Nil(t, repository.createdAccount)
			assert.Nil(t, repository.lastUpdateAccount)
			assert.Empty(t, transactor.audit.entries)
		})
	}
}

func TestServiceTransitionStateArchiveClosesActiveBankAccounts(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	id := uuid.New()
	companyID := uuid.New()
	accountID := uuid.New()
	existing := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateActive}
	updated := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateArchived, UpdatedAt: fixedNow}
	closed := customer.BankAccount{
		ID:         accountID,
		CustomerID: id,
		BankName:   "Sberbank",
		State:      customer.BankAccountStateClosed,
		ValidTo:    fixedNow,
		UpdatedAt:  fixedNow,
	}
	repository := &fakeRepository{
		byID:             existing,
		updated:          updated,
		closedByCustomer: []customer.BankAccount{closed},
	}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	result, err := service.TransitionState(context.Background(), testActor, id, companyID, customer.StateArchived)
	require.NoError(t, err)
	assert.Equal(t, updated, result)

	require.Equal(t, 1, repository.closeActiveBankAccountsCall)
	assert.Equal(t, companyID, repository.lastCloseActiveCompanyID)
	assert.Equal(t, id, repository.lastCloseActiveCustomerID)
	assert.Equal(t, fixedNow, repository.lastCloseActiveClosedAt)

	require.Len(t, transactor.audit.entries, 2)

	closedEntry := transactor.audit.entries[0]
	assert.Equal(t, audit.ActionBankAccountClosed, closedEntry.Action)
	assert.Equal(t, audit.EntityTypeBankAccount, closedEntry.EntityType)
	assert.Equal(t, audit.EntityTypeCustomer, closedEntry.RootEntityType)
	assert.Equal(t, id, closedEntry.RootEntityID)
	assert.Equal(t, accountID, closedEntry.EntityID)
	assert.Equal(t, testActor, closedEntry.Actor)
	assert.Equal(t, fixedNow, closedEntry.CreatedAt)
	assert.Contains(t, string(closedEntry.Changes), `"state":["active","closed"]`)
	assert.Contains(t, string(closedEntry.Changes), `"valid_to":[null,"`+fixedNow.UTC().Format(time.RFC3339Nano)+`"]`)

	archivedEntry := transactor.audit.entries[1]
	assert.Equal(t, audit.ActionCustomerArchived, archivedEntry.Action)
	assert.Equal(t, id, archivedEntry.EntityID)
}

func TestServiceTransitionStateArchiveWithoutActiveAccounts(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	id := uuid.New()
	companyID := uuid.New()
	existing := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateActive}
	updated := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateArchived, UpdatedAt: fixedNow}
	repository := &fakeRepository{byID: existing, updated: updated, closedByCustomer: []customer.BankAccount{}}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	_, err := service.TransitionState(context.Background(), testActor, id, companyID, customer.StateArchived)
	require.NoError(t, err)

	require.Equal(t, 1, repository.closeActiveBankAccountsCall)
	require.Len(t, transactor.audit.entries, 1)
	assert.Equal(t, audit.ActionCustomerArchived, transactor.audit.entries[0].Action)
}

func TestServiceTransitionStateRestoreKeepsClosedAccounts(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	id := uuid.New()
	companyID := uuid.New()
	existing := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateArchived}
	updated := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateActive, UpdatedAt: fixedNow}
	repository := &fakeRepository{byID: existing, updated: updated}
	transactor := newTestTransactor(repository)
	service := newTestService(transactor, func() time.Time { return fixedNow })

	_, err := service.TransitionState(context.Background(), testActor, id, companyID, customer.StateActive)
	require.NoError(t, err)

	assert.Equal(t, 0, repository.closeActiveBankAccountsCall)
	require.Len(t, transactor.audit.entries, 1)
	assert.Equal(t, audit.ActionCustomerStateChanged, transactor.audit.entries[0].Action)
}
