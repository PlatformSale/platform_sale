package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PlatformSale/platform_sale/internal/apikey"
	auditpostgres "github.com/PlatformSale/platform_sale/internal/audit/postgres"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

type Transactor struct {
	pool *pgxpool.Pool
}

func NewTransactor(pool *pgxpool.Pool) *Transactor {
	return &Transactor{pool: pool}
}

func (t *Transactor) WithinTx(ctx context.Context, fn func(repos apikey.Repositories) error) error {
	return platformpostgres.WithTx(ctx, t.pool, func(tx pgx.Tx) error {
		return fn(apikey.Repositories{
			APIKeys: NewRepository(tx),
			Audit:   auditpostgres.NewRepository(tx),
		})
	})
}
