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

func TestApplyCompanyUpdate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	c := &Customer{Kind: KindCompany, Name: "Old", Company: &CompanyDetails{LegalName: "Old Ltd"}}

	err := c.ApplyCompanyUpdate(UpdateCompanyInput{
		Email:       "  NEW@Example.com ",
		LegalName:   "New Ltd",
		CountryCode: "us",
	}, now)
	require.NoError(t, err)

	assert.Equal(t, "New Ltd", c.Name)
	assert.Equal(t, "new@example.com", c.Email)
	assert.Equal(t, "US", c.Company.CountryCode)
	assert.Equal(t, now, c.UpdatedAt)
}

func TestApplyCompanyUpdateRejectsWrongKind(t *testing.T) {
	t.Parallel()

	c := &Customer{Kind: KindIndividual}
	err := c.ApplyCompanyUpdate(UpdateCompanyInput{LegalName: "Acme"}, time.Now())
	require.ErrorIs(t, err, ErrInvalidKind)
}

func TestApplyIndividualUpdate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	birthDate := time.Date(1990, 1, 31, 12, 0, 0, 0, time.FixedZone("MSK", 3*60*60))
	c := &Customer{Kind: KindIndividual}

	err := c.ApplyIndividualUpdate(UpdateIndividualInput{
		FirstName: "Ivan",
		LastName:  "Petrov",
		BirthDate: birthDate,
	}, now)
	require.NoError(t, err)

	assert.Equal(t, "Ivan Petrov", c.Name)
	assert.Equal(t, now, c.UpdatedAt)
	assert.Equal(t, time.UTC, c.Individual.BirthDate.Location())
	assert.True(t, birthDate.Equal(c.Individual.BirthDate))
}

func TestApplyIndividualUpdateRejectsWrongKind(t *testing.T) {
	t.Parallel()

	c := &Customer{Kind: KindCompany}
	err := c.ApplyIndividualUpdate(UpdateIndividualInput{FirstName: "Ivan", LastName: "Petrov"}, time.Now())
	require.ErrorIs(t, err, ErrInvalidKind)
}
