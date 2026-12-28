package audit_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
)

func TestActorConstructorsAndValidation(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	apiKeyID := uuid.New()

	cases := []struct {
		name  string
		actor audit.Actor
	}{
		{name: "user", actor: audit.UserActor(userID)},
		{name: "api key", actor: audit.APIKeyActor(apiKeyID)},
		{name: "job", actor: audit.JobActor(42)},
		{name: "system", actor: audit.SystemActor()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.NoError(t, tc.actor.Validate())
		})
	}

	assert.Equal(t, audit.Actor{Type: audit.ActorTypeUser, ID: userID.String()}, audit.UserActor(userID))
	assert.Equal(t, audit.Actor{Type: audit.ActorTypeAPIKey, ID: apiKeyID.String()}, audit.APIKeyActor(apiKeyID))
	assert.Equal(t, audit.Actor{Type: audit.ActorTypeJob, ID: "42"}, audit.JobActor(42))
	assert.Equal(t, audit.Actor{Type: audit.ActorTypeSystem, ID: ""}, audit.SystemActor())
}

func TestActorValidationRejectsInvalid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		actor audit.Actor
	}{
		{name: "unknown type", actor: audit.Actor{Type: "robot", ID: "1"}},
		{name: "empty type", actor: audit.Actor{ID: "1"}},
		{name: "system with id", actor: audit.Actor{Type: audit.ActorTypeSystem, ID: "1"}},
		{name: "user without id", actor: audit.Actor{Type: audit.ActorTypeUser}},
		{name: "user with invalid uuid", actor: audit.Actor{Type: audit.ActorTypeUser, ID: "not-a-uuid"}},
		{name: "user with nil uuid", actor: audit.Actor{Type: audit.ActorTypeUser, ID: uuid.Nil.String()}},
		{name: "api key without id", actor: audit.Actor{Type: audit.ActorTypeAPIKey}},
		{name: "api key with invalid uuid", actor: audit.Actor{Type: audit.ActorTypeAPIKey, ID: "bad"}},
		{name: "job without id", actor: audit.Actor{Type: audit.ActorTypeJob}},
		{name: "job with non-integer id", actor: audit.Actor{Type: audit.ActorTypeJob, ID: "abc"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.actor.Validate()
			require.Error(t, err)
			assert.ErrorIs(t, err, audit.ErrInvalidActor)
		})
	}
}
