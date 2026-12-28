package customer

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
)

type Repository interface {
	Create(ctx context.Context, c *Customer) (*Customer, error)
	GetByID(ctx context.Context, id, companyID uuid.UUID) (*Customer, error)
	ListByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID, limit, offset int) ([]Customer, error)
	CountByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID) (int64, error)
	UpdateState(ctx context.Context, id, companyID uuid.UUID, currentState, nextState State, updatedAt time.Time) (*Customer, error)
	CreateBankAccount(ctx context.Context, companyID uuid.UUID, a *BankAccount) (*BankAccount, error)
	GetBankAccountByID(ctx context.Context, companyID, id, customerID uuid.UUID) (*BankAccount, error)
	ListBankAccounts(ctx context.Context, companyID, customerID uuid.UUID) ([]BankAccount, error)
	CloseBankAccount(ctx context.Context, companyID, id, customerID uuid.UUID, validTo time.Time) (*BankAccount, error)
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

func (s *Service) CreateCompany(ctx context.Context, input CreateCompanyInput) (*Customer, error) {
	c, err := NewCompanyCustomer(input, s.now())
	if err != nil {
		return nil, err
	}

	return s.repository.Create(ctx, c)
}

func (s *Service) CreateIndividual(ctx context.Context, input CreateIndividualInput) (*Customer, error) {
	c, err := NewIndividualCustomer(input, s.now())
	if err != nil {
		return nil, err
	}

	return s.repository.Create(ctx, c)
}

func (s *Service) GetByID(ctx context.Context, id, companyID uuid.UUID) (*Customer, error) {
	return s.repository.GetByID(ctx, id, companyID)
}

func (s *Service) ListByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID, limit, offset int) ([]Customer, error) {
	if err := pagination.Validate(limit, offset); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPagination, err)
	}

	return s.repository.ListByBusinessLine(ctx, companyID, businessLineID, limit, offset)
}

func (s *Service) CountByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID) (int64, error) {
	return s.repository.CountByBusinessLine(ctx, companyID, businessLineID)
}

func (s *Service) TransitionState(ctx context.Context, id, companyID uuid.UUID, next State) (*Customer, error) {
	c, err := s.repository.GetByID(ctx, id, companyID)
	if err != nil {
		return nil, err
	}

	currentState := c.State
	if err := c.Transition(next); err != nil {
		return nil, err
	}

	c.UpdatedAt = s.now().UTC()

	return s.repository.UpdateState(ctx, c.ID, c.CompanyID, currentState, c.State, c.UpdatedAt)
}

func (s *Service) CreateBankAccount(ctx context.Context, companyID, customerID uuid.UUID, input CreateBankAccountInput) (*BankAccount, error) {
	if _, err := s.repository.GetByID(ctx, customerID, companyID); err != nil {
		return nil, err
	}

	a, err := NewBankAccount(customerID, input, s.now())
	if err != nil {
		return nil, err
	}

	return s.repository.CreateBankAccount(ctx, companyID, a)
}

func (s *Service) GetBankAccountByID(ctx context.Context, companyID, id, customerID uuid.UUID) (*BankAccount, error) {
	if _, err := s.repository.GetByID(ctx, customerID, companyID); err != nil {
		return nil, err
	}

	return s.repository.GetBankAccountByID(ctx, companyID, id, customerID)
}

func (s *Service) ListBankAccounts(ctx context.Context, companyID, customerID uuid.UUID) ([]BankAccount, error) {
	if _, err := s.repository.GetByID(ctx, customerID, companyID); err != nil {
		return nil, err
	}

	return s.repository.ListBankAccounts(ctx, companyID, customerID)
}

func (s *Service) CloseBankAccount(ctx context.Context, companyID, id, customerID uuid.UUID) (*BankAccount, error) {
	if _, err := s.repository.GetByID(ctx, customerID, companyID); err != nil {
		return nil, err
	}

	a, err := s.repository.GetBankAccountByID(ctx, companyID, id, customerID)
	if err != nil {
		return nil, err
	}

	if err := a.Close(s.now()); err != nil {
		return nil, err
	}

	return s.repository.CloseBankAccount(ctx, companyID, a.ID, a.CustomerID, a.ValidTo)
}
