package config

import (
	"errors"
	"net"
	"net/url"
	"os"
)

type Config struct {
	Database Database
}

type Database struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

func Load() (Config, error) {
	cfg := Config{
		Database: Database{
			Host:     os.Getenv("DB_HOST"),
			Port:     envOrDefault("DB_PORT", "5432"),
			User:     os.Getenv("DB_USER"),
			Password: os.Getenv("DB_PASSWORD"),
			Name:     os.Getenv("DB_NAME"),
			SSLMode:  envOrDefault("DB_SSLMODE", "disable"),
		},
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

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}
