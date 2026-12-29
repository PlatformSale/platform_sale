package audit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/user"
)

type fakeUserGetter struct {
	calls     int
	companyID uuid.UUID
	ids       []uuid.UUID
	res       []user.User
	err       error
}

func (g *fakeUserGetter) ListByCompanyAndIDs(_ context.Context, companyID uuid.UUID, ids []uuid.UUID) ([]user.User, error) {
	g.calls++
	g.companyID = companyID
	g.ids = ids
	if g.err != nil {
		return nil, g.err
	}

	return g.res, nil
}

type fakeAPIKeyGetter struct {
	calls     int
	companyID uuid.UUID
	ids       []uuid.UUID
	res       map[uuid.UUID]string
	err       error
}

func (g *fakeAPIKeyGetter) ListNamesByCompanyAndIDs(_ context.Context, companyID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	g.calls++
	g.companyID = companyID
	g.ids = ids
	if g.err != nil {
		return nil, g.err
	}

	return g.res, nil
}

func TestLabelResolver(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	userID := uuid.New()
	otherUserID := uuid.New()

	userActor := audit.UserActor(userID)
	otherUserActor := audit.UserActor(otherUserID)

	t.Run("system without lookup", func(t *testing.T) {
		t.Parallel()

		users := &fakeUserGetter{}
		keys := &fakeAPIKeyGetter{}
		resolver, err := audit.NewLabelResolver(users, keys)
		require.NoError(t, err)

		labels, err := resolver.Resolve(t.Context(), companyID, []audit.Actor{audit.SystemActor()})
		require.NoError(t, err)
		require.NotNil(t, labels[audit.SystemActor()])
		assert.Equal(t, "System", *labels[audit.SystemActor()])
		assert.Equal(t, 0, users.calls)
	})

	t.Run("users are batch loaded once", func(t *testing.T) {
		t.Parallel()

		users := &fakeUserGetter{res: []user.User{
			{ID: userID, CompanyID: companyID, Email: "user@example.com"},
			{ID: otherUserID, CompanyID: companyID, Email: "other@example.com"},
		}}
		keys := &fakeAPIKeyGetter{}
		resolver, err := audit.NewLabelResolver(users, keys)
		require.NoError(t, err)

		apiKeyActor := audit.APIKeyActor(uuid.New())
		jobActor := audit.JobActor(7)
		labels, err := resolver.Resolve(t.Context(), companyID, []audit.Actor{
			userActor,
			otherUserActor,
			userActor,
			audit.SystemActor(),
			apiKeyActor,
			jobActor,
		})
		require.NoError(t, err)

		require.NotNil(t, labels[userActor])
		assert.Equal(t, "user@example.com", *labels[userActor])
		require.NotNil(t, labels[otherUserActor])
		assert.Equal(t, "other@example.com", *labels[otherUserActor])
		require.NotNil(t, labels[audit.SystemActor()])
		assert.Equal(t, "System", *labels[audit.SystemActor()])
		label, ok := labels[apiKeyActor]
		assert.True(t, ok)
		assert.Nil(t, label)
		label, ok = labels[jobActor]
		assert.True(t, ok)
		assert.Nil(t, label)

		assert.Equal(t, 1, users.calls)
		assert.Equal(t, companyID, users.companyID)
		assert.ElementsMatch(t, []uuid.UUID{userID, otherUserID}, users.ids)
	})

	t.Run("missing user and invalid ids resolve to nil", func(t *testing.T) {
		t.Parallel()

		users := &fakeUserGetter{res: []user.User{
			{ID: userID, CompanyID: companyID, Email: "user@example.com"},
		}}
		keys := &fakeAPIKeyGetter{}
		resolver, err := audit.NewLabelResolver(users, keys)
		require.NoError(t, err)

		invalidActor := audit.Actor{Type: audit.ActorTypeUser, ID: "not-a-uuid"}
		labels, err := resolver.Resolve(t.Context(), companyID, []audit.Actor{
			userActor,
			otherUserActor,
			invalidActor,
		})
		require.NoError(t, err)

		require.NotNil(t, labels[userActor])
		assert.Equal(t, "user@example.com", *labels[userActor])
		assert.Nil(t, labels[otherUserActor])
		assert.Nil(t, labels[invalidActor])
		assert.Equal(t, []uuid.UUID{userID, otherUserID}, users.ids)
	})

	t.Run("only invalid user id avoids lookup", func(t *testing.T) {
		t.Parallel()

		users := &fakeUserGetter{}
		keys := &fakeAPIKeyGetter{}
		resolver, err := audit.NewLabelResolver(users, keys)
		require.NoError(t, err)

		labels, err := resolver.Resolve(t.Context(), companyID, []audit.Actor{
			{Type: audit.ActorTypeUser, ID: "not-a-uuid"},
			{Type: audit.ActorTypeUser, ID: uuid.Nil.String()},
		})
		require.NoError(t, err)
		for _, actor := range []audit.Actor{
			{Type: audit.ActorTypeUser, ID: "not-a-uuid"},
			{Type: audit.ActorTypeUser, ID: uuid.Nil.String()},
		} {
			assert.Nil(t, labels[actor])
		}
		assert.Equal(t, 0, users.calls)
	})

	t.Run("lookup error propagates", func(t *testing.T) {
		t.Parallel()

		users := &fakeUserGetter{err: errors.New("db down")}
		keys := &fakeAPIKeyGetter{}
		resolver, err := audit.NewLabelResolver(users, keys)
		require.NoError(t, err)

		labels, err := resolver.Resolve(t.Context(), companyID, []audit.Actor{userActor})
		require.Error(t, err)
		assert.Nil(t, labels)
	})

	t.Run("requires user getter", func(t *testing.T) {
		t.Parallel()

		_, err := audit.NewLabelResolver(nil, &fakeAPIKeyGetter{})
		require.Error(t, err)
	})

	t.Run("requires api key getter", func(t *testing.T) {
		t.Parallel()

		_, err := audit.NewLabelResolver(&fakeUserGetter{}, nil)
		require.Error(t, err)
	})

	t.Run("api keys are batch loaded once and resolve to name", func(t *testing.T) {
		t.Parallel()

		keyID := uuid.New()
		missingKeyID := uuid.New()
		apiKeyActor := audit.APIKeyActor(keyID)
		missingActor := audit.APIKeyActor(missingKeyID)
		users := &fakeUserGetter{}
		keys := &fakeAPIKeyGetter{res: map[uuid.UUID]string{keyID: "CI key"}}
		resolver, err := audit.NewLabelResolver(users, keys)
		require.NoError(t, err)

		labels, err := resolver.Resolve(t.Context(), companyID, []audit.Actor{
			apiKeyActor,
			apiKeyActor,
			missingActor,
			audit.SystemActor(),
		})
		require.NoError(t, err)

		require.NotNil(t, labels[apiKeyActor])
		assert.Equal(t, "CI key", *labels[apiKeyActor])
		assert.Nil(t, labels[missingActor])
		require.NotNil(t, labels[audit.SystemActor()])
		assert.Equal(t, "System", *labels[audit.SystemActor()])
		assert.Equal(t, 0, users.calls)
		assert.Equal(t, 1, keys.calls)
		assert.Equal(t, companyID, keys.companyID)
		assert.ElementsMatch(t, []uuid.UUID{keyID, missingKeyID}, keys.ids)
	})

	t.Run("api key lookup error propagates", func(t *testing.T) {
		t.Parallel()

		keys := &fakeAPIKeyGetter{err: errors.New("db down")}
		resolver, err := audit.NewLabelResolver(&fakeUserGetter{}, keys)
		require.NoError(t, err)

		labels, err := resolver.Resolve(t.Context(), companyID, []audit.Actor{audit.APIKeyActor(uuid.New())})
		require.Error(t, err)
		assert.Nil(t, labels)
	})
}
