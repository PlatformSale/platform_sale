package user

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
)

type Repository interface {
	Create(ctx context.Context, user User) (*User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByCompanyAndEmail(ctx context.Context, companyID uuid.UUID, email string) (*User, error)
	ListByCompany(ctx context.Context, companyID uuid.UUID, limit, offset int) ([]User, error)
	UpdateState(ctx context.Context, id uuid.UUID, currentState, nextState State, updatedAt time.Time) (*User, error)
}

type Service struct {
	repository Repository
	now        func() time.Time
}

func NewService(repository Repository, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}

	return &Service{
		repository: repository,
		now:        now,
	}
}

type CreateUserInput struct {
	CompanyID uuid.UUID
	Email     string
}

func (s *Service) Create(ctx context.Context, input CreateUserInput) (*User, error) {
	user, err := New(input.CompanyID, input.Email, s.now())
	if err != nil {
		return nil, err
	}

	return s.repository.Create(ctx, *user)
}

func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*User, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *Service) GetByCompanyAndEmail(ctx context.Context, companyID uuid.UUID, email string) (*User, error) {
	normalizedEmail, err := NormalizeEmail(email)
	if err != nil {
		return nil, err
	}

	return s.repository.GetByCompanyAndEmail(ctx, companyID, normalizedEmail)
}

func (s *Service) ListByCompany(ctx context.Context, companyID uuid.UUID, limit, offset int) ([]User, error) {
	if err := pagination.Validate(limit, offset); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPagination, err)
	}

	return s.repository.ListByCompany(ctx, companyID, limit, offset)
}

func (s *Service) TransitionState(ctx context.Context, id uuid.UUID, next State) (*User, error) {
	u, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	currentState := u.State
	if err := u.Transition(next); err != nil {
		return nil, err
	}

	u.UpdatedAt = s.now().UTC()

	return s.repository.UpdateState(ctx, u.ID, currentState, u.State, u.UpdatedAt)
}
