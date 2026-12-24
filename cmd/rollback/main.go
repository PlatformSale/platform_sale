package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/PlatformSale/platform_sale/internal/platform/config"
	"github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

func main() {
	if err := run(); err != nil {
		slog.Error("rollback failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	steps := flag.Int("steps", 1, "number of migrations to roll back")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if err := postgres.Rollback(cfg.Database.DSN(), *steps); err != nil {
		return err
	}

	slog.Info("migrations rolled back", "steps", *steps)
	return nil
}
