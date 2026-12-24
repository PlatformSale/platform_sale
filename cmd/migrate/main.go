package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/PlatformSale/platform_sale/internal/platform/config"
	"github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

func main() {
	if err := run(); err != nil {
		slog.Error("migrate failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if err := postgres.Migrate(cfg.Database.DSN()); err != nil {
		return err
	}

	slog.Info("migrations applied")
	return nil
}
