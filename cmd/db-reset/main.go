package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/PlatformSale/platform_sale/internal/platform/config"
	"github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		slog.Error("database reset failed", "error", err)
		os.Exit(1)
	}
}

func run(input io.Reader, output io.Writer) error {
	if os.Getenv("APP_ENV") != "development" {
		return errors.New("database reset is only allowed with APP_ENV=development")
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if !strings.HasSuffix(cfg.Database.Name, "_development") {
		return errors.New("database reset is only allowed when DB_NAME ends with _development")
	}
	if err := confirmReset(input, output, cfg.Database); err != nil {
		return err
	}

	dsn := cfg.Database.DSN()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin schema reset: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		return fmt.Errorf("reset public schema: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit schema reset: %w", err)
	}

	if err := postgres.Migrate(dsn); err != nil {
		return fmt.Errorf("schema reset committed, but migrations failed: %w", err)
	}
	slog.Info("database reset complete")
	return nil
}

func confirmReset(input io.Reader, output io.Writer, db config.Database) error {
	if _, err := fmt.Fprintf(output,
		"Database: %s:%s / %s\nWARNING: All objects and data in schema public will be permanently deleted, including River jobs and migration history.\nStop the Go server and River worker before continuing.\nType the database name to confirm: ",
		db.Host, db.Port, db.Name); err != nil {
		return fmt.Errorf("write confirmation prompt: %w", err)
	}
	line, err := bufio.NewReader(input).ReadString('\n')
	if err != nil {
		return fmt.Errorf("reset cancelled: read confirmation: %w", err)
	}
	if db.Name == "" || strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r") != db.Name {
		return errors.New("reset cancelled: database name does not match")
	}
	return nil
}
