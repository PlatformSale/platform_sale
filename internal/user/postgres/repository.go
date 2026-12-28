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

	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
	"github.com/PlatformSale/platform_sale/internal/user"
)

const (
	usersCompanyIDEmailKey = "users_company_id_email_key"
	usersCompanyIDFKey     = "users_company_id_fkey"
)

type Repository struct {
	queries *Queries
}

func NewRepository(db DBTX) *Repository {
	return &Repository{
		queries: New(db),
	}
}

func (r *Repository) Create(ctx context.Context, u user.User) (*user.User, error) {
	row, err := r.queries.CreateUser(ctx, CreateUserParams{
		CompanyID: u.CompanyID,
		Email:     u.Email,
		State:     string(u.State),
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch {
			case pgErr.Code == pgerrcode.UniqueViolation && pgErr.ConstraintName == usersCompanyIDEmailKey:
				return nil, user.ErrEmailTaken
			case pgErr.Code == pgerrcode.ForeignKeyViolation && pgErr.ConstraintName == usersCompanyIDFKey:
				return nil, user.ErrCompanyNotFound
			}
		}

		return nil, fmt.Errorf("create user: %w", err)
	}

	created := toDomain(row)
	return &created, nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*user.User, error) {
	row, err := r.queries.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, user.ErrNotFound
		}

		return nil, fmt.Errorf("get user by id: %w", err)
	}

	result := toDomain(row)
	return &result, nil
}

func (r *Repository) ListByCompanyAndIDs(ctx context.Context, companyID uuid.UUID, ids []uuid.UUID) ([]user.User, error) {
	rows, err := r.queries.ListUsersByCompanyAndIDs(ctx, ListUsersByCompanyAndIDsParams{
		CompanyID: companyID,
		Ids:       ids,
	})
	if err != nil {
		return nil, fmt.Errorf("list users by company and ids: %w", err)
	}

	users := make([]user.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, toDomain(row))
	}

	return users, nil
}

func (r *Repository) GetByCompanyAndEmail(ctx context.Context, companyID uuid.UUID, email string) (*user.User, error) {
	row, err := r.queries.GetUserByCompanyAndEmail(ctx, GetUserByCompanyAndEmailParams{
		CompanyID: companyID,
		Lower:     email,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, user.ErrNotFound
		}

		return nil, fmt.Errorf("get user by company and email: %w", err)
	}

	result := toDomain(row)
	return &result, nil
}

func (r *Repository) ListByCompany(ctx context.Context, companyID uuid.UUID, limit, offset int) ([]user.User, error) {
	if err := pagination.Validate(limit, offset); err != nil {
		return nil, fmt.Errorf("%w: %v", user.ErrInvalidPagination, err)
	}

	rows, err := r.queries.ListUsersByCompany(ctx, ListUsersByCompanyParams{
		CompanyID: companyID,
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("list users by company: %w", err)
	}

	users := make([]user.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, toDomain(row))
	}

	return users, nil
}

func (r *Repository) UpdateState(ctx context.Context, id uuid.UUID, currentState, nextState user.State, updatedAt time.Time) (*user.User, error) {
	row, err := r.queries.UpdateUserState(ctx, UpdateUserStateParams{
		NextState:    string(nextState),
		UpdatedAt:    updatedAt,
		ID:           id,
		CurrentState: string(currentState),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if _, getErr := r.queries.GetUserByID(ctx, id); getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, user.ErrNotFound
				}

				return nil, fmt.Errorf("get user by id: %w", getErr)
			}

			return nil, user.ErrStateConflict
		}

		return nil, fmt.Errorf("update user state: %w", err)
	}

	updated := toDomain(row)
	return &updated, nil
}

func toDomain(row User) user.User {
	return user.User{
		ID:        row.ID,
		CompanyID: row.CompanyID,
		Email:     row.Email,
		State:     user.State(row.State),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}
