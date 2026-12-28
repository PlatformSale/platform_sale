package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	auditpostgres "github.com/PlatformSale/platform_sale/internal/audit/postgres"
	companypostgres "github.com/PlatformSale/platform_sale/internal/company/postgres"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
	"github.com/PlatformSale/platform_sale/internal/registration"
	"github.com/PlatformSale/platform_sale/internal/registration/jobs"
	userpostgres "github.com/PlatformSale/platform_sale/internal/user/postgres"
)

type Transactor struct {
	pool        *pgxpool.Pool
	riverClient *river.Client[pgx.Tx]
}

func NewTransactor(pool *pgxpool.Pool, riverClient *river.Client[pgx.Tx]) *Transactor {
	return &Transactor{
		pool:        pool,
		riverClient: riverClient,
	}
}

func (t *Transactor) WithinTx(ctx context.Context, fn func(repos registration.Repositories) error) error {
	return platformpostgres.WithTx(ctx, t.pool, func(tx pgx.Tx) error {
		companies := companypostgres.NewRepository(tx)
		return fn(registration.Repositories{
			Companies:     companies,
			Users:         userpostgres.NewRepository(tx),
			BusinessLines: companies,
			Jobs:          jobs.NewEnqueuer(t.riverClient, tx),
			Audit:         auditpostgres.NewRepository(tx),
		})
	})
}
