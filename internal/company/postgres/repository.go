package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
)

const companiesDomainKey = "companies_domain_key"

type Repository struct {
	queries *Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		queries: New(pool),
	}
}

func (r *Repository) Create(ctx context.Context, c company.Company) (*company.Company, error) {
	row, err := r.queries.CreateCompany(ctx, CreateCompanyParams{
		Name:      c.Name,
		Domain:    c.Domain,
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.Code == pgerrcode.UniqueViolation &&
			pgErr.ConstraintName == companiesDomainKey {
			return nil, company.ErrDomainTaken
		}

		return nil, fmt.Errorf("create company: %w", err)
	}

	created := toDomain(row)
	return &created, nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*company.Company, error) {
	row, err := r.queries.GetCompanyByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, company.ErrNotFound
		}

		return nil, fmt.Errorf("get company by id: %w", err)
	}

	result := toDomain(row)
	return &result, nil
}

func (r *Repository) GetByDomain(ctx context.Context, domain string) (*company.Company, error) {
	row, err := r.queries.GetCompanyByDomain(ctx, domain)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, company.ErrNotFound
		}

		return nil, fmt.Errorf("get company by domain: %w", err)
	}

	result := toDomain(row)
	return &result, nil
}

func (r *Repository) List(ctx context.Context, limit, offset int) ([]company.Company, error) {
	if err := pagination.Validate(limit, offset); err != nil {
		return nil, fmt.Errorf("%w: %v", company.ErrInvalidPagination, err)
	}

	rows, err := r.queries.ListCompanies(ctx, ListCompaniesParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("list companies: %w", err)
	}

	companies := make([]company.Company, 0, len(rows))
	for _, row := range rows {
		companies = append(companies, toDomain(row))
	}

	return companies, nil
}

func toDomain(row Company) company.Company {
	return company.Company{
		ID:        row.ID,
		Name:      row.Name,
		Domain:    row.Domain,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}
