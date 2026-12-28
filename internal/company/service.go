package company

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
)

type Repository interface {
	Create(ctx context.Context, company Company) (*Company, error)
	GetByID(ctx context.Context, id uuid.UUID) (*Company, error)
	GetByDomain(ctx context.Context, domain string) (*Company, error)
	List(ctx context.Context, limit, offset int) ([]Company, error)
	ListBusinessLinesByCompany(ctx context.Context, companyID uuid.UUID) ([]BusinessLine, error)
	UpdateState(ctx context.Context, id uuid.UUID, currentState, nextState State, updatedAt time.Time) (*Company, error)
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

type CreateCompanyInput struct {
	Name   string
	Domain string
}

func (s *Service) Create(ctx context.Context, input CreateCompanyInput) (*Company, error) {
	company, err := New(input.Name, input.Domain, s.now())
	if err != nil {
		return nil, err
	}

	return s.repository.Create(ctx, *company)
}

func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*Company, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *Service) GetByDomain(ctx context.Context, domain string) (*Company, error) {
	normalizedDomain, err := NormalizeDomain(domain)
	if err != nil {
		return nil, err
	}

	return s.repository.GetByDomain(ctx, normalizedDomain)
}

func (s *Service) List(ctx context.Context, limit, offset int) ([]Company, error) {
	if err := pagination.Validate(limit, offset); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPagination, err)
	}

	return s.repository.List(ctx, limit, offset)
}

func (s *Service) ListBusinessLines(ctx context.Context, companyID uuid.UUID) ([]BusinessLine, error) {
	return s.repository.ListBusinessLinesByCompany(ctx, companyID)
}

func (s *Service) TransitionState(ctx context.Context, id uuid.UUID, next State) (*Company, error) {
	c, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	currentState := c.State
	if err := c.Transition(next); err != nil {
		return nil, err
	}

	c.UpdatedAt = s.now().UTC()

	return s.repository.UpdateState(ctx, c.ID, currentState, c.State, c.UpdatedAt)
}
