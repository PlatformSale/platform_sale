package customer_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/customer"
)

func TestNewBankAccount(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))
	customerID := uuid.New()

	t.Run("normalizes fields", func(t *testing.T) {
		t.Parallel()

		a, err := customer.NewBankAccount(customerID, customer.CreateBankAccountInput{
			Label:                "  Main account ",
			BankName:             " Sberbank ",
			BankIdentifier:       "044525225",
			AccountNumber:        "40817810000000000000",
			IBAN:                 " ru66 0445 2522 5400 0000 0000 ",
			CorrespondentAccount: "30101810400000000225",
			CurrencyCode:         " rub ",
		}, now)
		require.NoError(t, err)

		assert.Equal(t, uuid.Nil, a.ID)
		assert.Equal(t, customerID, a.CustomerID)
		assert.Equal(t, "Main account", a.Label)
		assert.Equal(t, "Sberbank", a.BankName)
		assert.Equal(t, "044525225", a.BankIdentifier)
		assert.Equal(t, "40817810000000000000", a.AccountNumber)
		assert.Equal(t, "RU6604452522540000000000", a.IBAN)
		assert.Equal(t, "30101810400000000225", a.CorrespondentAccount)
		assert.Equal(t, "RUB", a.CurrencyCode)
		assert.Equal(t, customer.BankAccountStateActive, a.State)
		assert.Equal(t, now.UTC(), a.ValidFrom)
		assert.True(t, a.ValidTo.IsZero())
		assert.Equal(t, now.UTC(), a.CreatedAt)
		assert.Equal(t, now.UTC(), a.UpdatedAt)
	})

	t.Run("rejects empty customer", func(t *testing.T) {
		t.Parallel()

		_, err := customer.NewBankAccount(uuid.Nil, customer.CreateBankAccountInput{
			BankName:      "Sberbank",
			AccountNumber: "40817810000000000000",
			CurrencyCode:  "RUB",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidBankAccount)
	})

	t.Run("rejects missing required fields", func(t *testing.T) {
		t.Parallel()

		_, err := customer.NewBankAccount(customerID, customer.CreateBankAccountInput{
			AccountNumber: "40817810000000000000",
			CurrencyCode:  "RUB",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidBankAccount)

		_, err = customer.NewBankAccount(customerID, customer.CreateBankAccountInput{
			BankName:     "Sberbank",
			CurrencyCode: "RUB",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidBankAccount)

		_, err = customer.NewBankAccount(customerID, customer.CreateBankAccountInput{
			BankName:      "Sberbank",
			AccountNumber: "40817810000000000000",
		}, now)
		require.ErrorIs(t, err, customer.ErrInvalidCurrencyCode)
	})
}

func TestBankAccountClose(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	closedAt := time.Date(2026, 12, 25, 10, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))

	a, err := customer.NewBankAccount(uuid.New(), customer.CreateBankAccountInput{
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
	}, createdAt)
	require.NoError(t, err)

	require.NoError(t, a.Close(closedAt))

	assert.Equal(t, customer.BankAccountStateClosed, a.State)
	assert.Equal(t, closedAt.UTC(), a.ValidTo)
	assert.Equal(t, closedAt.UTC(), a.UpdatedAt)
	assert.Equal(t, createdAt.UTC(), a.CreatedAt)
	assert.Equal(t, createdAt.UTC(), a.ValidFrom)
}

func TestBankAccountCloseRejectsSecondClose(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	a, err := customer.NewBankAccount(uuid.New(), customer.CreateBankAccountInput{
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
	}, now)
	require.NoError(t, err)

	require.NoError(t, a.Close(now))
	err = a.Close(now)
	require.ErrorIs(t, err, customer.ErrInvalidBankAccountTransition)
}
