package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditpostgres "github.com/PlatformSale/platform_sale/internal/audit/postgres"
	"github.com/PlatformSale/platform_sale/internal/company"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

type Transactor struct {
	pool *pgxpool.Pool
}

func NewTransactor(pool *pgxpool.Pool) *Transactor {
	return &Transactor{pool: pool}
}

func (t *Transactor) WithinTx(ctx context.Context, fn func(repos company.BusinessLineRepositories) error) error {
	return platformpostgres.WithTx(ctx, t.pool, func(tx pgx.Tx) error {
		return fn(company.BusinessLineRepositories{
			BusinessLines: NewRepository(tx),
			Audit:         auditpostgres.NewRepository(tx),
		})
	})
}
