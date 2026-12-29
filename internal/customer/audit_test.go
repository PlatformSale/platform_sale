package customer

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
)

func TestNewCustomerCreatedEntry(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	actor := audit.UserActor(uuid.New())
	c := &Customer{
		ID:             uuid.New(),
		CompanyID:      companyID,
		BusinessLineID: uuid.New(),
		Kind:           KindCompany,
		Name:           "Acme",
		Email:          "buyer@example.com",
		State:          StateActive,
		CreatedAt:      now,
		Company: &CompanyDetails{
			LegalName:   "Acme Ltd",
			CountryCode: "RU",
		},
	}

	entry, err := newCustomerCreatedEntry(c, actor, now)
	require.NoError(t, err)

	assert.Equal(t, companyID, entry.CompanyID)
	assert.Equal(t, audit.EntityTypeCompany, entry.RootEntityType)
	assert.Equal(t, companyID, entry.RootEntityID)
	assert.Equal(t, audit.EntityTypeCustomer, entry.EntityType)
	assert.Equal(t, c.ID, entry.EntityID)
	assert.Equal(t, audit.ActionCustomerCreated, entry.Action)
	assert.Equal(t, actor, entry.Actor)
	assert.Equal(t, now, entry.CreatedAt)
	require.NoError(t, entry.Validate())
}

func TestNewCustomerUpdatedEntry(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	actor := audit.UserActor(uuid.New())
	before := &Customer{
		ID:        uuid.New(),
		CompanyID: companyID,
		Kind:      KindCompany,
		Name:      "Old Name",
		Email:     "old@example.com",
		Company: &CompanyDetails{
			LegalName:   "Old Ltd",
			CountryCode: "RU",
		},
	}
	after := &Customer{
		ID:        before.ID,
		CompanyID: companyID,
		Kind:      KindCompany,
		Name:      "New Name",
		Email:     "new@example.com",
		Company: &CompanyDetails{
			LegalName:   "New Ltd",
			CountryCode: "RU",
		},
	}

	entry, err := newCustomerUpdatedEntry(before, after, actor, now)
	require.NoError(t, err)

	assert.Equal(t, audit.ActionCustomerUpdated, entry.Action)
	require.NoError(t, entry.Validate())
	assert.Contains(t, string(entry.Changes), `"name"`)
	assert.Contains(t, string(entry.Changes), `"Old Name"`)
	assert.Contains(t, string(entry.Changes), `"New Name"`)
	assert.Contains(t, string(entry.Changes), `"legal_name"`)
	assert.NotContains(t, string(entry.Changes), `"country_code"`)
}

func TestNewCustomerArchivedEntry(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	customerID := uuid.New()
	actor := audit.UserActor(uuid.New())

	entry, err := newCustomerArchivedEntry(companyID, customerID, StateActive, StateArchived, actor, now)
	require.NoError(t, err)

	assert.Equal(t, audit.ActionCustomerArchived, entry.Action)
	assert.Contains(t, string(entry.Changes), `"state"`)
	require.NoError(t, entry.Validate())
}

func TestNewCustomerStateChangedEntry(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	customerID := uuid.New()
	actor := audit.UserActor(uuid.New())

	entry, err := newCustomerStateChangedEntry(companyID, customerID, StateArchived, StateActive, actor, now)
	require.NoError(t, err)

	assert.Equal(t, audit.ActionCustomerStateChanged, entry.Action)
	assert.Contains(t, string(entry.Changes), `"state"`)
	require.NoError(t, entry.Validate())
}

func TestNewBankAccountAuditEntries(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	customerID := uuid.New()
	accountID := uuid.New()
	actor := audit.UserActor(uuid.New())

	t.Run("created", func(t *testing.T) {
		t.Parallel()

		a := &BankAccount{
			ID:                   accountID,
			CustomerID:           customerID,
			Label:                "Main",
			BankName:             "Sberbank",
			AccountNumber:        "40817810000000000000",
			IBAN:                 "RU6604452522540000000000",
			CorrespondentAccount: "30101810400000000225",
			CurrencyCode:         "RUB",
			State:                BankAccountStateActive,
		}

		entry, err := newBankAccountCreatedEntry(companyID, a, actor, now)
		require.NoError(t, err)

		assert.Equal(t, companyID, entry.CompanyID)
		assert.Equal(t, audit.EntityTypeCustomer, entry.RootEntityType)
		assert.Equal(t, customerID, entry.RootEntityID)
		assert.Equal(t, audit.EntityTypeBankAccount, entry.EntityType)
		assert.Equal(t, accountID, entry.EntityID)
		assert.Equal(t, audit.ActionBankAccountCreated, entry.Action)
		assert.Equal(t, actor, entry.Actor)
		assert.Equal(t, now, entry.CreatedAt)
		require.NoError(t, entry.Validate())
		assert.Contains(t, string(entry.Changes), `"bank_name"`)
		assert.Contains(t, string(entry.Changes), `"account_number"`)
		assert.Contains(t, string(entry.Changes), `"label"`)
	})

	t.Run("updated", func(t *testing.T) {
		t.Parallel()

		before := &BankAccount{ID: accountID, CustomerID: customerID, Label: "Old", BankName: "Bank", AccountNumber: "1", CurrencyCode: "RUB"}
		after := &BankAccount{ID: accountID, CustomerID: customerID, Label: "New", BankName: "Bank", AccountNumber: "1", CurrencyCode: "RUB"}

		entry, err := newBankAccountUpdatedEntry(companyID, before, after, actor, now)
		require.NoError(t, err)

		assert.Equal(t, audit.ActionBankAccountUpdated, entry.Action)
		require.NoError(t, entry.Validate())
		assert.Contains(t, string(entry.Changes), `"label"`)
		assert.Contains(t, string(entry.Changes), `"Old"`)
		assert.Contains(t, string(entry.Changes), `"New"`)
		assert.NotContains(t, string(entry.Changes), `"bank_name"`)
	})

	t.Run("updated no changes", func(t *testing.T) {
		t.Parallel()

		before := &BankAccount{ID: accountID, CustomerID: customerID, BankName: "Bank", AccountNumber: "1", CurrencyCode: "RUB"}
		after := *before

		entry, err := newBankAccountUpdatedEntry(companyID, before, &after, actor, now)
		require.NoError(t, err)
		assert.Nil(t, entry)
	})

	t.Run("closed", func(t *testing.T) {
		t.Parallel()

		before := &BankAccount{ID: accountID, CustomerID: customerID, State: BankAccountStateActive}
		after := &BankAccount{ID: accountID, CustomerID: customerID, State: BankAccountStateClosed, ValidTo: now}

		entry, err := newBankAccountClosedEntry(companyID, before, after, actor, now)
		require.NoError(t, err)

		assert.Equal(t, audit.ActionBankAccountClosed, entry.Action)
		require.NoError(t, entry.Validate())
		assert.Contains(t, string(entry.Changes), `"state"`)
		assert.Contains(t, string(entry.Changes), `"valid_to"`)
		assert.Contains(t, string(entry.Changes), now.Format(time.RFC3339Nano))
	})
}

func auditStringPtr(value string) *string {
	return &value
}

func TestApplyCompanyUpdate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	c := &Customer{Kind: KindCompany, Name: "Old", Company: &CompanyDetails{LegalName: "Old Ltd"}}

	err := c.ApplyCompanyUpdate(UpdateCompanyInput{
		Name:        auditStringPtr(""),
		Email:       auditStringPtr("  NEW@Example.com "),
		LegalName:   auditStringPtr("New Ltd"),
		CountryCode: auditStringPtr("us"),
	}, now)
	require.NoError(t, err)

	assert.Equal(t, "New Ltd", c.Name)
	assert.Equal(t, "new@example.com", c.Email)
	assert.Equal(t, "US", c.Company.CountryCode)
	assert.Equal(t, now, c.UpdatedAt)
}

func TestApplyCompanyUpdateKeepsAbsentFields(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	c := &Customer{
		Kind:    KindCompany,
		Name:    "Custom Name",
		Email:   "old@example.com",
		TaxID:   "7701234567",
		Company: &CompanyDetails{LegalName: "Old Ltd", CountryCode: "RU"},
	}

	err := c.ApplyCompanyUpdate(UpdateCompanyInput{
		LegalName: auditStringPtr("New Ltd"),
	}, now)
	require.NoError(t, err)

	assert.Equal(t, "Custom Name", c.Name)
	assert.Equal(t, "old@example.com", c.Email)
	assert.Equal(t, "7701234567", c.TaxID)
	assert.Equal(t, "New Ltd", c.Company.LegalName)
	assert.Equal(t, "RU", c.Company.CountryCode)
	assert.Equal(t, now, c.UpdatedAt)
}

func TestApplyCompanyUpdateNoOpDoesNotBumpVersion(t *testing.T) {
	t.Parallel()

	updatedAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	c := &Customer{
		Kind:      KindCompany,
		Name:      "Acme",
		Company:   &CompanyDetails{LegalName: "Acme Ltd", CountryCode: "RU"},
		UpdatedAt: updatedAt,
	}

	err := c.ApplyCompanyUpdate(UpdateCompanyInput{
		Name:        auditStringPtr(" Acme "),
		LegalName:   auditStringPtr("Acme Ltd"),
		CountryCode: auditStringPtr("ru"),
	}, updatedAt.Add(time.Hour))
	require.NoError(t, err)

	assert.Equal(t, updatedAt, c.UpdatedAt)
}

func TestApplyCompanyUpdateRejectsWrongKind(t *testing.T) {
	t.Parallel()

	c := &Customer{Kind: KindIndividual}
	err := c.ApplyCompanyUpdate(UpdateCompanyInput{LegalName: auditStringPtr("Acme")}, time.Now())
	require.ErrorIs(t, err, ErrInvalidKind)
}

func TestApplyIndividualUpdate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	birthDate := time.Date(1990, 1, 31, 12, 0, 0, 0, time.FixedZone("MSK", 3*60*60))
	c := &Customer{Kind: KindIndividual}

	err := c.ApplyIndividualUpdate(UpdateIndividualInput{
		Name:      auditStringPtr(""),
		FirstName: auditStringPtr("Ivan"),
		LastName:  auditStringPtr("Petrov"),
		BirthDate: &birthDate,
	}, now)
	require.NoError(t, err)

	assert.Equal(t, "Ivan Petrov", c.Name)
	assert.Equal(t, now, c.UpdatedAt)
	assert.Equal(t, time.UTC, c.Individual.BirthDate.Location())
	assert.True(t, birthDate.Equal(c.Individual.BirthDate))
}

func TestApplyIndividualUpdateKeepsAbsentNameAndFields(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	c := &Customer{
		Kind: KindIndividual,
		Name: "Custom Name",
		Individual: &IndividualDetails{
			FirstName:  "Ivan",
			LastName:   "Petrov",
			MiddleName: "Ivanovich",
		},
	}

	err := c.ApplyIndividualUpdate(UpdateIndividualInput{
		LastName: auditStringPtr("Sidorov"),
	}, now)
	require.NoError(t, err)

	assert.Equal(t, "Custom Name", c.Name)
	assert.Equal(t, "Ivan", c.Individual.FirstName)
	assert.Equal(t, "Sidorov", c.Individual.LastName)
	assert.Equal(t, "Ivanovich", c.Individual.MiddleName)
	assert.Equal(t, now, c.UpdatedAt)
}

func TestApplyIndividualUpdateRejectsWrongKind(t *testing.T) {
	t.Parallel()

	c := &Customer{Kind: KindCompany}
	err := c.ApplyIndividualUpdate(UpdateIndividualInput{
		FirstName: auditStringPtr("Ivan"),
		LastName:  auditStringPtr("Petrov"),
	}, time.Now())
	require.ErrorIs(t, err, ErrInvalidKind)
}
