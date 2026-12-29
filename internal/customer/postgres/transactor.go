package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditpostgres "github.com/PlatformSale/platform_sale/internal/audit/postgres"
	"github.com/PlatformSale/platform_sale/internal/customer"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

type Transactor struct {
	pool *pgxpool.Pool
}

func NewTransactor(pool *pgxpool.Pool) *Transactor {
	return &Transactor{pool: pool}
}

func (t *Transactor) WithinTx(ctx context.Context, fn func(repos customer.Repositories) error) error {
	return platformpostgres.WithTx(ctx, t.pool, func(tx pgx.Tx) error {
		return fn(customer.Repositories{
			Customers: NewRepository(tx),
			Audit:     auditpostgres.NewRepository(tx),
		})
	})
}
