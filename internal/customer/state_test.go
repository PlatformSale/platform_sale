package customer_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/customer"
)

func TestStateTransitions(t *testing.T) {
	t.Parallel()

	require.True(t, customer.StateActive.CanTransitionTo(customer.StateArchived))
	require.True(t, customer.StateArchived.CanTransitionTo(customer.StateActive))
	require.False(t, customer.StateActive.CanTransitionTo(customer.StateActive))

	next, err := customer.StateActive.Transition(customer.StateArchived)
	require.NoError(t, err)
	require.Equal(t, customer.StateArchived, next)

	_, err = customer.StateActive.Transition(customer.StateActive)
	require.ErrorIs(t, err, customer.ErrInvalidTransition)

	_, err = customer.State("missing").Transition(customer.StateActive)
	require.ErrorIs(t, err, customer.ErrInvalidState)
}

func TestBankAccountStateTransitions(t *testing.T) {
	t.Parallel()

	require.True(t, customer.BankAccountStateActive.CanTransitionTo(customer.BankAccountStateClosed))
	require.False(t, customer.BankAccountStateClosed.CanTransitionTo(customer.BankAccountStateActive))

	next, err := customer.BankAccountStateActive.Transition(customer.BankAccountStateClosed)
	require.NoError(t, err)
	require.Equal(t, customer.BankAccountStateClosed, next)

	_, err = customer.BankAccountStateClosed.Transition(customer.BankAccountStateActive)
	require.ErrorIs(t, err, customer.ErrInvalidBankAccountTransition)
}
