package company_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
)

func TestBusinessLineStateTransitions(t *testing.T) {
	t.Parallel()

	t.Run("allows valid transitions", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			from company.BusinessLineState
			to   company.BusinessLineState
		}{
			{from: company.BusinessLineStateActive, to: company.BusinessLineStateArchived},
			{from: company.BusinessLineStateArchived, to: company.BusinessLineStateActive},
		}

		for _, tc := range cases {
			next, err := tc.from.Transition(tc.to)
			require.NoError(t, err)
			assert.Equal(t, tc.to, next)
		}
	})

	t.Run("rejects same-state transitions", func(t *testing.T) {
		t.Parallel()

		for _, state := range []company.BusinessLineState{company.BusinessLineStateActive, company.BusinessLineStateArchived} {
			_, err := state.Transition(state)
			require.ErrorIs(t, err, company.ErrInvalidBusinessLineTransition)
		}
	})

	t.Run("rejects unknown states", func(t *testing.T) {
		t.Parallel()

		_, err := company.BusinessLineState("deleted").Transition(company.BusinessLineStateActive)
		require.ErrorIs(t, err, company.ErrInvalidBusinessLineState)

		_, err = company.BusinessLineStateActive.Transition("deleted")
		require.ErrorIs(t, err, company.ErrInvalidBusinessLineState)
	})
}

func TestBusinessLineTransition(t *testing.T) {
	t.Parallel()

	l, err := company.NewBusinessLine(uuid.New(), "Development", time.Now())
	require.NoError(t, err)
	assert.Equal(t, company.BusinessLineStateActive, l.State)

	require.NoError(t, l.Transition(company.BusinessLineStateArchived))
	assert.Equal(t, company.BusinessLineStateArchived, l.State)

	require.NoError(t, l.Transition(company.BusinessLineStateActive))
	assert.Equal(t, company.BusinessLineStateActive, l.State)

	err = l.Transition(company.BusinessLineStateActive)
	require.ErrorIs(t, err, company.ErrInvalidBusinessLineTransition)
	assert.Equal(t, company.BusinessLineStateActive, l.State)
}
