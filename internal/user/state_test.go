package user_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/user"
)

func TestStateTransitions(t *testing.T) {
	t.Parallel()

	t.Run("allows valid transitions", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			from user.State
			to   user.State
		}{
			{from: user.StatePending, to: user.StateActive},
			{from: user.StateActive, to: user.StateInactive},
			{from: user.StateInactive, to: user.StateActive},
		}

		for _, tc := range cases {
			next, err := tc.from.Transition(tc.to)
			require.NoError(t, err)
			assert.Equal(t, tc.to, next)
		}
	})

	t.Run("rejects same-state transitions", func(t *testing.T) {
		t.Parallel()

		for _, state := range []user.State{user.StatePending, user.StateInactive, user.StateActive} {
			_, err := state.Transition(state)
			require.ErrorIs(t, err, user.ErrInvalidTransition)
		}
	})

	t.Run("rejects pending to inactive transition", func(t *testing.T) {
		t.Parallel()

		_, err := user.StatePending.Transition(user.StateInactive)
		require.ErrorIs(t, err, user.ErrInvalidTransition)
	})

	t.Run("rejects unknown states", func(t *testing.T) {
		t.Parallel()

		_, err := user.State("deleted").Transition(user.StateActive)
		require.ErrorIs(t, err, user.ErrInvalidState)

		_, err = user.StateInactive.Transition("deleted")
		require.ErrorIs(t, err, user.ErrInvalidState)
	})
}

func TestUserTransition(t *testing.T) {
	t.Parallel()

	u, err := user.New(uuid.New(), "user@example.com", time.Now())
	require.NoError(t, err)
	assert.Equal(t, user.StatePending, u.State)

	require.NoError(t, u.Transition(user.StateActive))
	assert.Equal(t, user.StateActive, u.State)

	require.NoError(t, u.Transition(user.StateInactive))
	assert.Equal(t, user.StateInactive, u.State)

	require.NoError(t, u.Transition(user.StateActive))
	assert.Equal(t, user.StateActive, u.State)

	err = u.Transition(user.StateActive)
	require.ErrorIs(t, err, user.ErrInvalidTransition)
	assert.Equal(t, user.StateActive, u.State)
}
