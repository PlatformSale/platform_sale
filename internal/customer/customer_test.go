package customer_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/customer"
)

func TestNewCompanyCustomer(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))

	t.Run("normalizes fields and derives display name", func(t *testing.T) {
		t.Parallel()

		c, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
			CompanyID:          uuid.New(),
			BusinessLineID:     uuid.New(),
			Email:              "  BUYER@Example.COM ",
			TaxID:              " 7701234567 ",
			LegalName:          "Acme Ltd",
			LegalNameShort:     "Acme",
			RegistrationNumber: "123456789",
			CountryCode:        " ru ",
		}, now)
		require.NoError(t, err)

		assert.Equal(t, uuid.Nil, c.ID)
		assert.Equal(t, customer.KindCompany, c.Kind)
		assert.Equal(t, "Acme", c.Name)
		assert.Equal(t, "buyer@example.com", c.Email)
		assert.Equal(t, "7701234567", c.TaxID)
		assert.Equal(t, customer.StateActive, c.State)
		assert.Equal(t, now.UTC(), c.CreatedAt)
		assert.Equal(t, now.UTC(), c.UpdatedAt)
		require.NotNil(t, c.Company)
		assert.Equal(t, "Acme Ltd", c.Company.LegalName)
		assert.Equal(t, "Acme", c.Company.LegalNameShort)
		assert.Equal(t, "123456789", c.Company.RegistrationNumber)
		assert.Equal(t, "RU", c.Company.CountryCode)
		assert.Nil(t, c.Individual)
	})

	t.Run("falls back to legal name for display", func(t *testing.T) {
		t.Parallel()

		c, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.New(),
			LegalName:      "Acme Ltd",
		}, now)
		require.NoError(t, err)
		assert.Equal(t, "Acme Ltd", c.Name)
	})

	t.Run("uses explicit display name", func(t *testing.T) {
		t.Parallel()

		c, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.New(),
			Name:           "  Acme Online  ",
			LegalName:      "Acme Ltd",
		}, now)
		require.NoError(t, err)
		assert.Equal(t, "Acme Online", c.Name)
	})

	t.Run("rejects missing company or business line", func(t *testing.T) {
		t.Parallel()

		_, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
			CompanyID:      uuid.Nil,
			LegalName:      "Acme",
			BusinessLineID: uuid.New(),
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidCompanyID)

		_, err = customer.NewCompanyCustomer(customer.CreateCompanyInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.Nil,
			LegalName:      "Acme",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidBusinessLineID)
	})

	t.Run("rejects missing legal name", func(t *testing.T) {
		t.Parallel()

		_, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.New(),
			LegalName:      "  ",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidName)
	})

	t.Run("rejects invalid email", func(t *testing.T) {
		t.Parallel()

		_, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.New(),
			LegalName:      "Acme",
			Email:          "not-an-email",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidEmail)
	})

	t.Run("rejects invalid country code", func(t *testing.T) {
		t.Parallel()

		_, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.New(),
			LegalName:      "Acme",
			CountryCode:    "RUS",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidCountryCode)
	})
}

func TestNewIndividualCustomer(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	t.Run("normalizes fields and derives display name", func(t *testing.T) {
		t.Parallel()

		birthDate := time.Date(1990, 5, 1, 0, 0, 0, 0, time.UTC)
		c, err := customer.NewIndividualCustomer(customer.CreateIndividualInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.New(),
			Email:          "  person@Example.com ",
			FirstName:      " Ivan ",
			LastName:       "Petrov",
			MiddleName:     "Ivanovich",
			BirthDate:      birthDate,
		}, now)
		require.NoError(t, err)

		assert.Equal(t, customer.KindIndividual, c.Kind)
		assert.Equal(t, "Ivan Ivanovich Petrov", c.Name)
		assert.Equal(t, "person@example.com", c.Email)
		assert.Equal(t, customer.StateActive, c.State)
		require.NotNil(t, c.Individual)
		assert.Equal(t, "Ivan", c.Individual.FirstName)
		assert.Equal(t, "Petrov", c.Individual.LastName)
		assert.Equal(t, "Ivanovich", c.Individual.MiddleName)
		assert.Equal(t, birthDate, c.Individual.BirthDate)
		assert.Nil(t, c.Company)
	})

	t.Run("uses explicit display name", func(t *testing.T) {
		t.Parallel()

		c, err := customer.NewIndividualCustomer(customer.CreateIndividualInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.New(),
			Name:           "P. Ivanov",
			FirstName:      "Ivan",
			LastName:       "Petrov",
		}, now)
		require.NoError(t, err)
		assert.Equal(t, "P. Ivanov", c.Name)
	})

	t.Run("rejects missing first or last name", func(t *testing.T) {
		t.Parallel()

		_, err := customer.NewIndividualCustomer(customer.CreateIndividualInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.New(),
			FirstName:      "Ivan",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidName)

		_, err = customer.NewIndividualCustomer(customer.CreateIndividualInput{
			CompanyID:      uuid.New(),
			BusinessLineID: uuid.New(),
			LastName:       "Petrov",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidName)
	})
}

func TestNormalizeOptionalEmail(t *testing.T) {
	t.Parallel()

	email, err := customer.NormalizeOptionalEmail("  ")
	require.NoError(t, err)
	assert.Equal(t, "", email)

	email, err = customer.NormalizeOptionalEmail("User@Example.COM ")
	require.NoError(t, err)
	assert.Equal(t, "user@example.com", email)

	for _, raw := range []string{"a@", "@b", "a b@c.com", "a@b@c"} {
		_, err := customer.NormalizeOptionalEmail(raw)
		require.ErrorIs(t, err, customer.ErrInvalidEmail, "raw %q", raw)
	}
}

func TestNormalizeTaxID(t *testing.T) {
	t.Parallel()

	value, err := customer.NormalizeTaxID(" 7701234567 ")
	require.NoError(t, err)
	assert.Equal(t, "7701234567", value)

	value, err = customer.NormalizeTaxID("   ")
	require.NoError(t, err)
	assert.Equal(t, "", value)

	_, err = customer.NormalizeTaxID(strings.Repeat("1", customer.MaxTaxIDLength+1))
	require.ErrorIs(t, err, customer.ErrInvalidTaxID)
}

func TestNormalizeCountryAndCurrencyCode(t *testing.T) {
	t.Parallel()

	country, err := customer.NormalizeCountryCode(" ru ")
	require.NoError(t, err)
	assert.Equal(t, "RU", country)

	country, err = customer.NormalizeCountryCode("")
	require.NoError(t, err)
	assert.Equal(t, "", country)

	_, err = customer.NormalizeCountryCode("RUS")
	require.ErrorIs(t, err, customer.ErrInvalidCountryCode)

	currency, err := customer.NormalizeCurrencyCode("usd")
	require.NoError(t, err)
	assert.Equal(t, "USD", currency)

	_, err = customer.NormalizeCurrencyCode("")
	require.ErrorIs(t, err, customer.ErrInvalidCurrencyCode)

	_, err = customer.NormalizeCurrencyCode("US")
	require.ErrorIs(t, err, customer.ErrInvalidCurrencyCode)
}

func TestCustomerTransition(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	c, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		LegalName:      "Acme",
	}, now)
	require.NoError(t, err)

	require.NoError(t, c.Transition(customer.StateArchived))
	assert.Equal(t, customer.StateArchived, c.State)

	require.NoError(t, c.Transition(customer.StateActive))
	assert.Equal(t, customer.StateActive, c.State)

	err = c.Transition(customer.StateActive)
	require.ErrorIs(t, err, customer.ErrInvalidTransition)
}
