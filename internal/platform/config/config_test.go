package config_test

import (
	"strings"
	"testing"
	"time"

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
		t.Setenv("DB_LOG_QUERIES", "")

		cfg, err := config.Load()
		require.NoError(t, err)

		assert.Equal(t, "postgres://postgres:secret@postgres:5432/platform_sale_development?sslmode=disable", cfg.Database.DSN())
		assert.False(t, cfg.Database.LogQueries)
	})

	t.Run("uses configured values", func(t *testing.T) {
		t.Setenv("DB_HOST", "db.internal")
		t.Setenv("DB_PORT", "6432")
		t.Setenv("DB_USER", "app")
		t.Setenv("DB_PASSWORD", "p@ss word")
		t.Setenv("DB_NAME", "platform_sale_test")
		t.Setenv("DB_SSLMODE", "require")
		t.Setenv("DB_LOG_QUERIES", "true")

		cfg, err := config.Load()
		require.NoError(t, err)

		assert.Equal(t, "postgres://app:p%40ss%20word@db.internal:6432/platform_sale_test?sslmode=require", cfg.Database.DSN())
		assert.True(t, cfg.Database.LogQueries)
	})

	t.Run("rejects invalid query logging flag", func(t *testing.T) {
		t.Setenv("DB_HOST", "postgres")
		t.Setenv("DB_USER", "postgres")
		t.Setenv("DB_NAME", "platform_sale_development")
		t.Setenv("DB_LOG_QUERIES", "maybe")

		_, err := config.Load()
		require.Error(t, err)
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

func TestLoadServer(t *testing.T) {
	setDatabaseEnv := func(t *testing.T) {
		t.Helper()
		t.Setenv("DB_HOST", "postgres")
		t.Setenv("DB_USER", "postgres")
		t.Setenv("DB_NAME", "platform_sale_development")
	}

	t.Run("loads server defaults", func(t *testing.T) {
		setDatabaseEnv(t)
		t.Setenv("PLATFORM_DOMAIN", "  Main-Domain.COM  ")
		t.Setenv("HTTP_ADDR", "")
		t.Setenv("BASE_URL", "")
		t.Setenv("TOKEN_SECRET", "")
		t.Setenv("TOKEN_SECRET_OLD", "")
		t.Setenv("COOKIE_SECURE", "")
		t.Setenv("HTTP_READ_HEADER_TIMEOUT", "")
		t.Setenv("HTTP_READ_TIMEOUT", "")
		t.Setenv("HTTP_WRITE_TIMEOUT", "")
		t.Setenv("HTTP_IDLE_TIMEOUT", "")

		cfg, err := config.Load()
		require.NoError(t, err)

		assert.Equal(t, ":8080", cfg.Server.Addr)
		assert.Equal(t, "main-domain.com", cfg.Server.PlatformDomain)
		assert.Equal(t, "https://main-domain.com", cfg.Server.PublicBaseURL())
		assert.True(t, cfg.Server.CookieSecure)
		assert.Equal(t, 5*time.Second, cfg.Server.ReadHeaderTimeout)
		assert.Equal(t, 15*time.Second, cfg.Server.ReadTimeout)
		assert.Equal(t, 30*time.Second, cfg.Server.WriteTimeout)
		assert.Equal(t, 60*time.Second, cfg.Server.IdleTimeout)
		assert.Error(t, cfg.Server.Validate())
	})

	t.Run("loads configured server values", func(t *testing.T) {
		setDatabaseEnv(t)
		t.Setenv("PLATFORM_DOMAIN", "main-domain.com")
		t.Setenv("HTTP_ADDR", "127.0.0.1:9000")
		t.Setenv("BASE_URL", "http://main-domain.com:8080/")
		t.Setenv("TOKEN_SECRET", strings.Repeat("a", 32))
		t.Setenv("TOKEN_SECRET_OLD", strings.Repeat("b", 32))
		t.Setenv("COOKIE_SECURE", "false")
		t.Setenv("HTTP_READ_HEADER_TIMEOUT", "2s")
		t.Setenv("HTTP_READ_TIMEOUT", "10s")
		t.Setenv("HTTP_WRITE_TIMEOUT", "20s")
		t.Setenv("HTTP_IDLE_TIMEOUT", "90s")

		cfg, err := config.Load()
		require.NoError(t, err)
		require.NoError(t, cfg.Server.Validate())

		assert.Equal(t, "127.0.0.1:9000", cfg.Server.Addr)
		assert.Equal(t, "main-domain.com", cfg.Server.PlatformDomain)
		assert.Equal(t, "http://main-domain.com:8080", cfg.Server.PublicBaseURL())
		assert.Equal(t, strings.Repeat("a", 32), cfg.Server.TokenSecret)
		assert.Equal(t, strings.Repeat("b", 32), cfg.Server.TokenSecretOld)
		assert.False(t, cfg.Server.CookieSecure)
		assert.Equal(t, 2*time.Second, cfg.Server.ReadHeaderTimeout)
		assert.Equal(t, 10*time.Second, cfg.Server.ReadTimeout)
		assert.Equal(t, 20*time.Second, cfg.Server.WriteTimeout)
		assert.Equal(t, 90*time.Second, cfg.Server.IdleTimeout)
	})

	t.Run("rejects invalid platform domain", func(t *testing.T) {
		setDatabaseEnv(t)
		t.Setenv("PLATFORM_DOMAIN", "bad domain")

		_, err := config.Load()
		require.Error(t, err)
	})

	t.Run("rejects invalid cookie secure", func(t *testing.T) {
		setDatabaseEnv(t)
		t.Setenv("COOKIE_SECURE", "maybe")

		_, err := config.Load()
		require.Error(t, err)
	})

	t.Run("rejects invalid timeout", func(t *testing.T) {
		setDatabaseEnv(t)
		t.Setenv("HTTP_READ_TIMEOUT", "soon")

		_, err := config.Load()
		require.Error(t, err)
	})

	t.Run("rejects non-positive timeout", func(t *testing.T) {
		setDatabaseEnv(t)
		t.Setenv("HTTP_IDLE_TIMEOUT", "0s")

		_, err := config.Load()
		require.Error(t, err)
	})
}

func TestServerValidate(t *testing.T) {
	t.Parallel()

	secret := strings.Repeat("a", 32)

	require.Error(t, (config.Server{TokenSecret: secret}).Validate())
	require.Error(t, (config.Server{PlatformDomain: "main-domain.com"}).Validate())
	require.Error(t, (config.Server{PlatformDomain: "main-domain.com", TokenSecret: "short"}).Validate())
	require.Error(t, (config.Server{
		PlatformDomain: "main-domain.com",
		TokenSecret:    secret,
		TokenSecretOld: "short",
	}).Validate())
	require.NoError(t, (config.Server{PlatformDomain: "main-domain.com", TokenSecret: secret}).Validate())
}
