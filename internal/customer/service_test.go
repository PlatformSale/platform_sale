package customer_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/customer"
)

type fakeRepository struct {
	createdCustomer   *customer.Customer
	createCustomerErr error
	byID              *customer.Customer
	byIDErr           error
	lastGetID         uuid.UUID
	lastGetCompanyID  uuid.UUID
	list              []customer.Customer
	listErr           error
	count             int64
	countErr          error
	updated           *customer.Customer
	updateErr         error
	lastUpdateID      uuid.UUID
	lastUpdateCompany uuid.UUID
	lastFrom          customer.State
	lastTo            customer.State
	lastUpdated       time.Time
	createdAccount    *customer.BankAccount
	createAccountErr  error
	accountByID       *customer.BankAccount
	accountByIDErr    error
	accounts          []customer.BankAccount
	accountsErr       error
	closedAccount     *customer.BankAccount
	closeErr          error
	lastCloseValidTo  time.Time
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

func (f *fakeRepository) GetByID(_ context.Context, id, companyID uuid.UUID) (*customer.Customer, error) {
	f.lastGetID = id
	f.lastGetCompanyID = companyID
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
	if f.updateErr != nil {
		return nil, f.updateErr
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

func (f *fakeRepository) CloseBankAccount(_ context.Context, _, _, _ uuid.UUID, validTo time.Time) (*customer.BankAccount, error) {
	f.lastCloseValidTo = validTo
	if f.closeErr != nil {
		return nil, f.closeErr
	}

	return f.closedAccount, nil
}

func TestServiceCreateCompany(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	repository := &fakeRepository{}
	service := customer.NewService(repository, func() time.Time { return fixedNow })

	created, err := service.CreateCompany(context.Background(), customer.CreateCompanyInput{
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
}

func TestServiceCreateIndividual(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{}
	service := customer.NewService(repository, nil)

	created, err := service.CreateIndividual(context.Background(), customer.CreateIndividualInput{
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		FirstName:      "Ivan",
		LastName:       "Petrov",
	})
	require.NoError(t, err)

	assert.Equal(t, customer.KindIndividual, created.Kind)
	assert.Equal(t, "Ivan Petrov", created.Name)
}

func TestServiceCreateValidationErrorDoesNotCallRepository(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{}
	service := customer.NewService(repository, nil)

	_, err := service.CreateCompany(context.Background(), customer.CreateCompanyInput{
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		LegalName:      "  ",
	})
	require.ErrorIs(t, err, customer.ErrInvalidName)
	assert.Nil(t, repository.createdCustomer)
}

func TestServiceCreatePropagatesRepositoryError(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{createCustomerErr: customer.ErrEmailTaken}
	service := customer.NewService(repository, nil)

	_, err := service.CreateCompany(context.Background(), customer.CreateCompanyInput{
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		LegalName:      "Acme",
		Email:          "buyer@example.com",
	})
	require.ErrorIs(t, err, customer.ErrEmailTaken)
}

func TestServiceGetByID(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	companyID := uuid.New()
	expected := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme"}
	repository := &fakeRepository{byID: expected}
	service := customer.NewService(repository, nil)

	found, err := service.GetByID(context.Background(), id, companyID)
	require.NoError(t, err)
	assert.Equal(t, expected, found)
	assert.Equal(t, id, repository.lastGetID)
	assert.Equal(t, companyID, repository.lastGetCompanyID)
}

func TestServiceListByBusinessLine(t *testing.T) {
	t.Parallel()

	expected := []customer.Customer{{ID: uuid.New(), Name: "Acme"}}
	repository := &fakeRepository{list: expected}
	service := customer.NewService(repository, nil)

	customers, err := service.ListByBusinessLine(context.Background(), uuid.New(), uuid.New(), 10, 0)
	require.NoError(t, err)
	assert.Equal(t, expected, customers)
}

func TestServiceCountByBusinessLine(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{count: 42}
	service := customer.NewService(repository, nil)

	count, err := service.CountByBusinessLine(context.Background(), uuid.New(), uuid.New())
	require.NoError(t, err)
	assert.Equal(t, int64(42), count)
}

func TestServiceCountByBusinessLinePropagatesError(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{countErr: customer.ErrNotFound}
	service := customer.NewService(repository, nil)

	_, err := service.CountByBusinessLine(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, customer.ErrNotFound)
}

func TestServiceListByBusinessLineRejectsInvalidPagination(t *testing.T) {
	t.Parallel()

	service := customer.NewService(&fakeRepository{}, nil)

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

func TestServiceTransitionState(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	id := uuid.New()
	companyID := uuid.New()
	existing := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateActive}
	updated := &customer.Customer{ID: id, CompanyID: companyID, Name: "Acme", State: customer.StateArchived, UpdatedAt: fixedNow}
	repository := &fakeRepository{byID: existing, updated: updated}
	service := customer.NewService(repository, func() time.Time { return fixedNow })

	result, err := service.TransitionState(context.Background(), id, companyID, customer.StateArchived)
	require.NoError(t, err)
	assert.Equal(t, updated, result)
	assert.Equal(t, id, repository.lastUpdateID)
	assert.Equal(t, companyID, repository.lastUpdateCompany)
	assert.Equal(t, customer.StateActive, repository.lastFrom)
	assert.Equal(t, customer.StateArchived, repository.lastTo)
	assert.Equal(t, fixedNow, repository.lastUpdated)
}

func TestServiceTransitionStateRejectsInvalidTransition(t *testing.T) {
	t.Parallel()

	existing := &customer.Customer{ID: uuid.New(), State: customer.StateActive}
	repository := &fakeRepository{byID: existing}
	service := customer.NewService(repository, nil)

	_, err := service.TransitionState(context.Background(), existing.ID, uuid.New(), customer.StateActive)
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
	service := customer.NewService(repository, func() time.Time { return fixedNow })

	created, err := service.CreateBankAccount(context.Background(), companyID, customerID, customer.CreateBankAccountInput{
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
}

func TestServiceBankAccountRejectsForeignTenant(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	repository := &fakeRepository{byIDErr: customer.ErrNotFound}
	service := customer.NewService(repository, nil)

	_, err := service.CreateBankAccount(context.Background(), companyID, uuid.New(), customer.CreateBankAccountInput{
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
	service := customer.NewService(repository, func() time.Time { return fixedNow })

	result, err := service.CloseBankAccount(context.Background(), companyID, id, customerID)
	require.NoError(t, err)
	assert.Equal(t, closed, result)
	assert.Equal(t, fixedNow, repository.lastCloseValidTo)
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
	service := customer.NewService(repository, nil)

	_, err := service.CloseBankAccount(context.Background(), companyID, existing.ID, customerID)
	require.ErrorIs(t, err, customer.ErrInvalidBankAccountTransition)
}
