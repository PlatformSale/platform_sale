package company_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
)

func TestStateTransitions(t *testing.T) {
	t.Parallel()

	t.Run("allows valid transitions", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			from company.State
			to   company.State
		}{
			{from: company.StatePending, to: company.StateActive},
			{from: company.StateActive, to: company.StateInactive},
			{from: company.StateInactive, to: company.StateActive},
		}

		for _, tc := range cases {
			next, err := tc.from.Transition(tc.to)
			require.NoError(t, err)
			assert.Equal(t, tc.to, next)
		}
	})

	t.Run("rejects same-state transitions", func(t *testing.T) {
		t.Parallel()

		for _, state := range []company.State{company.StatePending, company.StateInactive, company.StateActive} {
			_, err := state.Transition(state)
			require.ErrorIs(t, err, company.ErrInvalidTransition)
		}
	})

	t.Run("rejects pending to inactive transition", func(t *testing.T) {
		t.Parallel()

		_, err := company.StatePending.Transition(company.StateInactive)
		require.ErrorIs(t, err, company.ErrInvalidTransition)
	})

	t.Run("rejects unknown states", func(t *testing.T) {
		t.Parallel()

		_, err := company.State("deleted").Transition(company.StateActive)
		require.ErrorIs(t, err, company.ErrInvalidState)

		_, err = company.StateInactive.Transition("deleted")
		require.ErrorIs(t, err, company.ErrInvalidState)
	})
}

func TestCompanyTransition(t *testing.T) {
	t.Parallel()

	c, err := company.New("Acme", "acme.example.com", time.Now())
	require.NoError(t, err)
	assert.Equal(t, company.StatePending, c.State)

	require.NoError(t, c.Transition(company.StateActive))
	assert.Equal(t, company.StateActive, c.State)

	require.NoError(t, c.Transition(company.StateInactive))
	assert.Equal(t, company.StateInactive, c.State)

	require.NoError(t, c.Transition(company.StateActive))
	assert.Equal(t, company.StateActive, c.State)

	err = c.Transition(company.StateActive)
	require.ErrorIs(t, err, company.ErrInvalidTransition)
	assert.Equal(t, company.StateActive, c.State)
}
