package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/PlatformSale/platform_sale/internal/platform/hostname"
)

const minTokenSecretLength = 32

const (
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 15 * time.Second
	defaultWriteTimeout      = 30 * time.Second
	defaultIdleTimeout       = 60 * time.Second
)

type Config struct {
	Database Database
	Server   Server
}

type Database struct {
	Host       string
	Port       string
	User       string
	Password   string
	Name       string
	SSLMode    string
	LogQueries bool
}

type Server struct {
	Addr              string
	PlatformDomain    string
	BaseURL           string
	TokenSecret       string
	TokenSecretOld    string
	CookieSecure      bool
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
}

func Load() (Config, error) {
	server, err := loadServer()
	if err != nil {
		return Config{}, err
	}

	logQueries, err := boolEnv("DB_LOG_QUERIES", false)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		Database: Database{
			Host:       os.Getenv("DB_HOST"),
			Port:       envOrDefault("DB_PORT", "5432"),
			User:       os.Getenv("DB_USER"),
			Password:   os.Getenv("DB_PASSWORD"),
			Name:       os.Getenv("DB_NAME"),
			SSLMode:    envOrDefault("DB_SSLMODE", "disable"),
			LogQueries: logQueries,
		},
		Server: server,
	}

	if cfg.Database.Host == "" {
		return Config{}, errors.New("DB_HOST is required")
	}
	if cfg.Database.User == "" {
		return Config{}, errors.New("DB_USER is required")
	}
	if cfg.Database.Name == "" {
		return Config{}, errors.New("DB_NAME is required")
	}

	return cfg, nil
}

func loadServer() (Server, error) {
	platformDomain := strings.TrimSpace(os.Getenv("PLATFORM_DOMAIN"))
	if platformDomain != "" {
		normalized, err := hostname.Normalize(platformDomain)
		if err != nil {
			return Server{}, fmt.Errorf("PLATFORM_DOMAIN: %w", err)
		}
		platformDomain = normalized
	}

	cookieSecure, err := boolEnv("COOKIE_SECURE", true)
	if err != nil {
		return Server{}, err
	}

	readHeaderTimeout, err := durationEnv("HTTP_READ_HEADER_TIMEOUT", defaultReadHeaderTimeout)
	if err != nil {
		return Server{}, err
	}
	readTimeout, err := durationEnv("HTTP_READ_TIMEOUT", defaultReadTimeout)
	if err != nil {
		return Server{}, err
	}
	writeTimeout, err := durationEnv("HTTP_WRITE_TIMEOUT", defaultWriteTimeout)
	if err != nil {
		return Server{}, err
	}
	idleTimeout, err := durationEnv("HTTP_IDLE_TIMEOUT", defaultIdleTimeout)
	if err != nil {
		return Server{}, err
	}

	return Server{
		Addr:              envOrDefault("HTTP_ADDR", ":8080"),
		PlatformDomain:    platformDomain,
		BaseURL:           strings.TrimSpace(os.Getenv("BASE_URL")),
		TokenSecret:       os.Getenv("TOKEN_SECRET"),
		TokenSecretOld:    os.Getenv("TOKEN_SECRET_OLD"),
		CookieSecure:      cookieSecure,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}, nil
}

func durationEnv(name string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be positive", name)
	}

	return parsed, nil
}

func (s Server) Validate() error {
	if s.PlatformDomain == "" {
		return errors.New("PLATFORM_DOMAIN is required")
	}
	if len(s.TokenSecret) < minTokenSecretLength {
		return fmt.Errorf("TOKEN_SECRET must be at least %d bytes", minTokenSecretLength)
	}
	if s.TokenSecretOld != "" && len(s.TokenSecretOld) < minTokenSecretLength {
		return fmt.Errorf("TOKEN_SECRET_OLD must be at least %d bytes", minTokenSecretLength)
	}

	return nil
}

func (s Server) PublicBaseURL() string {
	baseURL := strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	if baseURL != "" {
		return baseURL
	}

	return "https://" + s.PlatformDomain
}

func (d Database) DSN() string {
	u := &url.URL{
		Scheme: "postgres",
		Host:   net.JoinHostPort(d.Host, d.Port),
		Path:   d.Name,
	}
	if d.Password != "" {
		u.User = url.UserPassword(d.User, d.Password)
	} else {
		u.User = url.User(d.User)
	}

	query := u.Query()
	query.Set("sslmode", d.SSLMode)
	u.RawQuery = query.Encode()

	return u.String()
}

func boolEnv(name string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}

	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s: %w", name, err)
	}

	return parsed, nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}
