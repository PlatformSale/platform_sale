package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/platform/config"
)

func TestLoad(t *testing.T) {
	t.Run("loads config with defaults", func(t *testing.T) {
		t.Setenv("DB_HOST", "postgres")
		t.Setenv("DB_PORT", "")
		t.Setenv("DB_USER", "postgres")
		t.Setenv("DB_PASSWORD", "secret")
		t.Setenv("DB_NAME", "platform_sale_development")
		t.Setenv("DB_SSLMODE", "")

		cfg, err := config.Load()
		require.NoError(t, err)

		assert.Equal(t, "postgres://postgres:secret@postgres:5432/platform_sale_development?sslmode=disable", cfg.Database.DSN())
	})

	t.Run("uses configured values", func(t *testing.T) {
		t.Setenv("DB_HOST", "db.internal")
		t.Setenv("DB_PORT", "6432")
		t.Setenv("DB_USER", "app")
		t.Setenv("DB_PASSWORD", "p@ss word")
		t.Setenv("DB_NAME", "platform_sale_test")
		t.Setenv("DB_SSLMODE", "require")

		cfg, err := config.Load()
		require.NoError(t, err)

		assert.Equal(t, "postgres://app:p%40ss%20word@db.internal:6432/platform_sale_test?sslmode=require", cfg.Database.DSN())
	})

	t.Run("requires database settings", func(t *testing.T) {
		cases := []struct {
			name string
			env  map[string]string
		}{
			{name: "missing host", env: map[string]string{"DB_HOST": "", "DB_USER": "postgres", "DB_NAME": "db"}},
			{name: "missing user", env: map[string]string{"DB_HOST": "postgres", "DB_USER": "", "DB_NAME": "db"}},
			{name: "missing name", env: map[string]string{"DB_HOST": "postgres", "DB_USER": "postgres", "DB_NAME": ""}},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				for key, value := range tc.env {
					t.Setenv(key, value)
				}

				_, err := config.Load()
				require.Error(t, err)
			})
		}
	})
}
