package apikey_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/apikey"
)

func TestResolveEffectiveBusinessLine(t *testing.T) {
	t.Parallel()

	keyLine := uuid.New()
	otherLine := uuid.New()

	t.Run("nil key returns requested as is", func(t *testing.T) {
		t.Parallel()

		resolved, err := apikey.ResolveEffectiveBusinessLine(nil, nil)
		require.NoError(t, err)
		assert.Nil(t, resolved)

		resolved, err = apikey.ResolveEffectiveBusinessLine(nil, &otherLine)
		require.NoError(t, err)
		require.NotNil(t, resolved)
		assert.Equal(t, otherLine, *resolved)
	})

	t.Run("key without business line returns requested as is", func(t *testing.T) {
		t.Parallel()

		key := &apikey.Key{ID: uuid.New()}

		resolved, err := apikey.ResolveEffectiveBusinessLine(key, nil)
		require.NoError(t, err)
		assert.Nil(t, resolved)

		resolved, err = apikey.ResolveEffectiveBusinessLine(key, &otherLine)
		require.NoError(t, err)
		require.NotNil(t, resolved)
		assert.Equal(t, otherLine, *resolved)
	})

	t.Run("key with business line and matching request", func(t *testing.T) {
		t.Parallel()

		key := &apikey.Key{ID: uuid.New(), BusinessLineID: &keyLine}

		resolved, err := apikey.ResolveEffectiveBusinessLine(key, &keyLine)
		require.NoError(t, err)
		require.NotNil(t, resolved)
		assert.Equal(t, keyLine, *resolved)
	})

	t.Run("key with business line and empty request resolves to key line", func(t *testing.T) {
		t.Parallel()

		key := &apikey.Key{ID: uuid.New(), BusinessLineID: &keyLine}

		resolved, err := apikey.ResolveEffectiveBusinessLine(key, nil)
		require.NoError(t, err)
		require.NotNil(t, resolved)
		assert.Equal(t, keyLine, *resolved)
	})

	t.Run("key with business line and different request is rejected", func(t *testing.T) {
		t.Parallel()

		key := &apikey.Key{ID: uuid.New(), BusinessLineID: &keyLine}

		resolved, err := apikey.ResolveEffectiveBusinessLine(key, &otherLine)
		require.ErrorIs(t, err, apikey.ErrBusinessLineMismatch)
		assert.Nil(t, resolved)
	})
}
