package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PlatformSale/platform_sale/internal/platform/config"
)

func TestRunRejectsNonDevelopment(t *testing.T) {
	for _, env := range []string{"", "production", "test"} {
		t.Run(env, func(t *testing.T) {
			t.Setenv("APP_ENV", env)
			var output bytes.Buffer
			err := run(strings.NewReader("platform_sale_development\n"), &output)
			if err == nil || !strings.Contains(err.Error(), "APP_ENV=development") {
				t.Fatalf("expected environment rejection, got %v", err)
			}
			if output.Len() != 0 {
				t.Fatal("must reject before prompting or connecting")
			}
		})
	}
}

func TestRunChecksDatabaseNameBeforeConfirmation(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("DB_HOST", "postgres")
	t.Setenv("DB_USER", "postgres")
	for _, name := range []string{
		"platform_sale", "platform_sale_production", "platform_sale_test",
		"platform_sale_development_backup", "platform_sale_DEVELOPMENT",
		"platform_sale_development ", "platform_sale_development", "other_development",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DB_NAME", name)
			var output bytes.Buffer
			// Empty input cancels allowed names before any database connection.
			err := run(strings.NewReader(""), &output)
			if err == nil {
				t.Fatal("expected rejection or cancelled confirmation")
			}
			if strings.HasSuffix(name, "_development") {
				if output.Len() == 0 || !strings.Contains(err.Error(), "read confirmation") {
					t.Fatalf("expected confirmation for development database, got %v", err)
				}
			} else if output.Len() != 0 || !strings.Contains(err.Error(), "DB_NAME ends with _development") {
				t.Fatalf("expected database name rejection before confirmation, got %v", err)
			}
		})
	}
}

func TestConfirmReset(t *testing.T) {
	db := config.Database{
		Host: "postgres", Port: "5432", Name: "platform_sale_development",
		User: "postgres", Password: "secret-password",
	}
	for _, tc := range []struct {
		name  string
		input string
		valid bool
	}{
		{name: "exact name", input: db.Name + "\n", valid: true},
		{name: "CRLF", input: db.Name + "\r\n", valid: true},
		{name: "wrong name", input: "production\n"},
		{name: "blank", input: "\n"},
		{name: "EOF"},
		{name: "incomplete line", input: db.Name},
		{name: "extra whitespace", input: " " + db.Name + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			err := confirmReset(strings.NewReader(tc.input), &output, db)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, got error %v", tc.valid, err)
			}
			if !strings.Contains(output.String(), "postgres:5432 / "+db.Name) {
				t.Fatal("prompt must identify the target database")
			}
			if strings.Contains(output.String(), db.Password) {
				t.Fatal("prompt must not expose password")
			}
		})
	}
}
