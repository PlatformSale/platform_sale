package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
)

const (
	companiesDomainKey         = "companies_domain_key"
	businessLinesActiveNameKey = "business_lines_company_active_name_key"
)

type Repository struct {
	queries *Queries
}

func NewRepository(db DBTX) *Repository {
	return &Repository{
		queries: New(db),
	}
}

func (r *Repository) Create(ctx context.Context, c company.Company) (*company.Company, error) {
	row, err := r.queries.CreateCompany(ctx, CreateCompanyParams{
		Name:      c.Name,
		Domain:    c.Domain,
		State:     string(c.State),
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

func (r *Repository) UpdateState(ctx context.Context, id uuid.UUID, currentState, nextState company.State, updatedAt time.Time) (*company.Company, error) {
	row, err := r.queries.UpdateCompanyState(ctx, UpdateCompanyStateParams{
		NextState:    string(nextState),
		UpdatedAt:    updatedAt,
		ID:           id,
		CurrentState: string(currentState),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if _, getErr := r.queries.GetCompanyByID(ctx, id); getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, company.ErrNotFound
				}

				return nil, fmt.Errorf("get company by id: %w", getErr)
			}

			return nil, company.ErrStateConflict
		}

		return nil, fmt.Errorf("update company state: %w", err)
	}

	updated := toDomain(row)
	return &updated, nil
}

func (r *Repository) CreateBusinessLine(ctx context.Context, l company.BusinessLine) (*company.BusinessLine, error) {
	row, err := r.queries.CreateBusinessLine(ctx, CreateBusinessLineParams{
		CompanyID: l.CompanyID,
		Name:      l.Name,
		State:     string(l.State),
		CreatedAt: l.CreatedAt,
		UpdatedAt: l.UpdatedAt,
	})
	if err != nil {
		if isBusinessLineActiveNameViolation(err) {
			return nil, company.ErrBusinessLineNameTaken
		}

		return nil, fmt.Errorf("create business line: %w", err)
	}

	created := toBusinessLineDomain(row)
	return &created, nil
}

func (r *Repository) GetBusinessLineByID(ctx context.Context, id uuid.UUID) (*company.BusinessLine, error) {
	row, err := r.queries.GetBusinessLineByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, company.ErrBusinessLineNotFound
		}

		return nil, fmt.Errorf("get business line by id: %w", err)
	}

	result := toBusinessLineDomain(row)
	return &result, nil
}

func (r *Repository) GetBusinessLineByIDForCompany(ctx context.Context, id, companyID uuid.UUID) (*company.BusinessLine, error) {
	row, err := r.queries.GetBusinessLineByIDForCompany(ctx, GetBusinessLineByIDForCompanyParams{
		ID:        id,
		CompanyID: companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, company.ErrBusinessLineNotFound
		}

		return nil, fmt.Errorf("get business line by id for company: %w", err)
	}

	result := toBusinessLineDomain(row)
	return &result, nil
}

func (r *Repository) GetDefaultBusinessLine(ctx context.Context, companyID uuid.UUID) (*company.BusinessLine, error) {
	row, err := r.queries.GetDefaultBusinessLine(ctx, companyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, company.ErrBusinessLineNotFound
		}

		return nil, fmt.Errorf("get default business line: %w", err)
	}

	result := toBusinessLineDomain(row)
	return &result, nil
}

func (r *Repository) ListBusinessLinesByCompany(ctx context.Context, companyID uuid.UUID) ([]company.BusinessLine, error) {
	rows, err := r.queries.ListBusinessLinesByCompany(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("list business lines by company: %w", err)
	}

	lines := make([]company.BusinessLine, 0, len(rows))
	for _, row := range rows {
		lines = append(lines, toBusinessLineDomain(row))
	}

	return lines, nil
}

func (r *Repository) UpdateBusinessLineName(
	ctx context.Context,
	l company.BusinessLine,
	expectedUpdatedAt *time.Time,
) (*company.BusinessLine, error) {
	row, err := r.queries.UpdateBusinessLineName(ctx, UpdateBusinessLineNameParams{
		Name:              l.Name,
		UpdatedAt:         l.UpdatedAt,
		ID:                l.ID,
		CompanyID:         l.CompanyID,
		ExpectedUpdatedAt: timestamptzParam(expectedUpdatedAt),
	})
	if err != nil {
		if isBusinessLineActiveNameViolation(err) {
			return nil, company.ErrBusinessLineNameTaken
		}
		if errors.Is(err, pgx.ErrNoRows) {
			if _, getErr := r.queries.GetBusinessLineByIDForCompany(ctx, GetBusinessLineByIDForCompanyParams{
				ID:        l.ID,
				CompanyID: l.CompanyID,
			}); getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, company.ErrBusinessLineNotFound
				}

				return nil, fmt.Errorf("get business line by id for company: %w", getErr)
			}

			return nil, company.ErrBusinessLineUpdateConflict
		}

		return nil, fmt.Errorf("update business line name: %w", err)
	}

	updated := toBusinessLineDomain(row)
	return &updated, nil
}

func (r *Repository) UpdateBusinessLineState(ctx context.Context, id, companyID uuid.UUID, currentState, nextState company.BusinessLineState, updatedAt time.Time) (*company.BusinessLine, error) {
	row, err := r.queries.UpdateBusinessLineState(ctx, UpdateBusinessLineStateParams{
		NextState:    string(nextState),
		UpdatedAt:    updatedAt,
		ID:           id,
		CompanyID:    companyID,
		CurrentState: string(currentState),
	})
	if err != nil {
		if isBusinessLineActiveNameViolation(err) {
			return nil, company.ErrBusinessLineNameTaken
		}
		if errors.Is(err, pgx.ErrNoRows) {
			if _, getErr := r.queries.GetBusinessLineByIDForCompany(ctx, GetBusinessLineByIDForCompanyParams{
				ID:        id,
				CompanyID: companyID,
			}); getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, company.ErrBusinessLineNotFound
				}

				return nil, fmt.Errorf("get business line by id for company: %w", getErr)
			}

			return nil, company.ErrBusinessLineStateConflict
		}

		return nil, fmt.Errorf("update business line state: %w", err)
	}

	updated := toBusinessLineDomain(row)
	return &updated, nil
}

func (r *Repository) LockActiveBusinessLinesByCompany(ctx context.Context, companyID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.queries.LockActiveBusinessLinesByCompany(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("lock active business lines by company: %w", err)
	}

	return ids, nil
}

func isBusinessLineActiveNameViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) &&
		pgErr.Code == pgerrcode.UniqueViolation &&
		pgErr.ConstraintName == businessLinesActiveNameKey
}

func timestamptzParam(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{Time: value.UTC(), Valid: true}
}

func toDomain(row Company) company.Company {
	return company.Company{
		ID:        row.ID,
		Name:      row.Name,
		Domain:    row.Domain,
		State:     company.State(row.State),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func toBusinessLineDomain(row BusinessLine) company.BusinessLine {
	return company.BusinessLine{
		ID:        row.ID,
		CompanyID: row.CompanyID,
		Name:      row.Name,
		State:     company.BusinessLineState(row.State),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}
