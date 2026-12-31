package customer

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
)

type Repository interface {
	Create(ctx context.Context, c *Customer) (*Customer, error)
	Update(ctx context.Context, c *Customer, expectedUpdatedAt *time.Time) (*Customer, error)
	GetByID(ctx context.Context, id uuid.UUID, scope access.Scope) (*Customer, error)
	ListByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID, limit, offset int) ([]Customer, error)
	CountByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID) (int64, error)
	UpdateState(ctx context.Context, id, companyID uuid.UUID, currentState, nextState State, updatedAt time.Time) (*Customer, error)
	CreateBankAccount(ctx context.Context, companyID uuid.UUID, a *BankAccount) (*BankAccount, error)
	GetBankAccountByID(ctx context.Context, companyID, id, customerID uuid.UUID) (*BankAccount, error)
	ListBankAccounts(ctx context.Context, companyID, customerID uuid.UUID) ([]BankAccount, error)
	UpdateBankAccount(ctx context.Context, companyID uuid.UUID, a *BankAccount, expectedUpdatedAt *time.Time) (*BankAccount, error)
	CloseBankAccount(ctx context.Context, companyID, id, customerID uuid.UUID, validTo time.Time) (*BankAccount, error)
	CloseActiveBankAccountsByCustomer(ctx context.Context, companyID, customerID uuid.UUID, closedAt time.Time) ([]BankAccount, error)
}

type Service struct {
	repository Repository
	transactor Transactor
	now        func() time.Time
}

func NewService(repository Repository, transactor Transactor, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}

	return &Service{
		repository: repository,
		transactor: transactor,
		now:        now,
	}
}

func (s *Service) CreateCompany(ctx context.Context, actor audit.Actor, input CreateCompanyInput) (*Customer, error) {
	var created *Customer

	err := s.transactor.WithinTx(ctx, func(repos Repositories) error {
		c, err := NewCompanyCustomer(input, s.now())
		if err != nil {
			return err
		}

		created, err = repos.Customers.Create(ctx, c)
		if err != nil {
			return err
		}

		entry, err := newCustomerCreatedEntry(created, actor, created.CreatedAt)
		if err != nil {
			return err
		}

		return recordAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (s *Service) CreateIndividual(ctx context.Context, actor audit.Actor, input CreateIndividualInput) (*Customer, error) {
	var created *Customer

	err := s.transactor.WithinTx(ctx, func(repos Repositories) error {
		c, err := NewIndividualCustomer(input, s.now())
		if err != nil {
			return err
		}

		created, err = repos.Customers.Create(ctx, c)
		if err != nil {
			return err
		}

		entry, err := newCustomerCreatedEntry(created, actor, created.CreatedAt)
		if err != nil {
			return err
		}

		return recordAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (s *Service) UpdateCompany(ctx context.Context, actor audit.Actor, id, companyID uuid.UUID, input UpdateCompanyInput) (*Customer, error) {
	var updated *Customer

	err := s.transactor.WithinTx(ctx, func(repos Repositories) error {
		current, err := repos.Customers.GetByID(ctx, id, access.Scope{CompanyID: companyID})
		if err != nil {
			return err
		}

		if current.State == StateArchived {
			return ErrArchived
		}

		before := *current
		if err := current.ApplyCompanyUpdate(input, s.now()); err != nil {
			return err
		}
		if *current == before && input.ExpectedUpdatedAt == nil {
			updated = current
			return nil
		}

		updated, err = repos.Customers.Update(ctx, current, input.ExpectedUpdatedAt)
		if err != nil {
			return err
		}

		entry, err := newCustomerUpdatedEntry(&before, updated, actor, updated.UpdatedAt)
		if err != nil {
			return err
		}

		return recordAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *Service) UpdateIndividual(ctx context.Context, actor audit.Actor, id, companyID uuid.UUID, input UpdateIndividualInput) (*Customer, error) {
	var updated *Customer

	err := s.transactor.WithinTx(ctx, func(repos Repositories) error {
		current, err := repos.Customers.GetByID(ctx, id, access.Scope{CompanyID: companyID})
		if err != nil {
			return err
		}

		if current.State == StateArchived {
			return ErrArchived
		}

		before := *current
		if err := current.ApplyIndividualUpdate(input, s.now()); err != nil {
			return err
		}
		if *current == before && input.ExpectedUpdatedAt == nil {
			updated = current
			return nil
		}

		updated, err = repos.Customers.Update(ctx, current, input.ExpectedUpdatedAt)
		if err != nil {
			return err
		}

		entry, err := newCustomerUpdatedEntry(&before, updated, actor, updated.UpdatedAt)
		if err != nil {
			return err
		}

		return recordAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *Service) GetByID(ctx context.Context, id uuid.UUID, scope access.Scope) (*Customer, error) {
	return s.repository.GetByID(ctx, id, scope)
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

func (s *Service) TransitionState(ctx context.Context, actor audit.Actor, id, companyID uuid.UUID, next State) (*Customer, error) {
	var updated *Customer

	err := s.transactor.WithinTx(ctx, func(repos Repositories) error {
		current, err := repos.Customers.GetByID(ctx, id, access.Scope{CompanyID: companyID})
		if err != nil {
			return err
		}

		currentState := current.State
		if err := current.Transition(next); err != nil {
			return err
		}

		current.UpdatedAt = s.now().UTC()

		updated, err = repos.Customers.UpdateState(ctx, current.ID, current.CompanyID, currentState, current.State, current.UpdatedAt)
		if err != nil {
			return err
		}

		if current.State == StateArchived {
			closedAccounts, closeErr := repos.Customers.CloseActiveBankAccountsByCustomer(ctx, updated.CompanyID, updated.ID, updated.UpdatedAt)
			if closeErr != nil {
				return closeErr
			}

			for i := range closedAccounts {
				closed := closedAccounts[i]
				before := closed
				before.State = BankAccountStateActive
				before.ValidTo = time.Time{}

				entry, entryErr := newBankAccountClosedEntry(updated.CompanyID, &before, &closed, actor, closed.UpdatedAt)
				if entryErr != nil {
					return entryErr
				}

				if err := recordAudit(ctx, repos.Audit, entry); err != nil {
					return err
				}
			}
		}

		entry, entryErr := newCustomerStateEntry(currentState, updated.State, actor, updated)
		if entryErr != nil {
			return entryErr
		}

		return recordAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *Service) CreateBankAccount(ctx context.Context, actor audit.Actor, companyID, customerID uuid.UUID, input CreateBankAccountInput) (*BankAccount, error) {
	var created *BankAccount

	err := s.transactor.WithinTx(ctx, func(repos Repositories) error {
		current, err := repos.Customers.GetByID(ctx, customerID, access.Scope{CompanyID: companyID})
		if err != nil {
			return err
		}

		if current.State == StateArchived {
			return ErrArchived
		}

		a, err := NewBankAccount(customerID, input, s.now())
		if err != nil {
			return err
		}

		created, err = repos.Customers.CreateBankAccount(ctx, companyID, a)
		if err != nil {
			return err
		}

		entry, err := newBankAccountCreatedEntry(companyID, created, actor, created.CreatedAt)
		if err != nil {
			return err
		}

		return recordAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (s *Service) GetBankAccountByID(ctx context.Context, companyID, id, customerID uuid.UUID) (*BankAccount, error) {
	if _, err := s.repository.GetByID(ctx, customerID, access.Scope{CompanyID: companyID}); err != nil {
		return nil, err
	}

	return s.repository.GetBankAccountByID(ctx, companyID, id, customerID)
}

func (s *Service) ListBankAccounts(ctx context.Context, companyID, customerID uuid.UUID) ([]BankAccount, error) {
	if _, err := s.repository.GetByID(ctx, customerID, access.Scope{CompanyID: companyID}); err != nil {
		return nil, err
	}

	return s.repository.ListBankAccounts(ctx, companyID, customerID)
}

func (s *Service) UpdateBankAccount(ctx context.Context, actor audit.Actor, companyID, id, customerID uuid.UUID, input UpdateBankAccountInput) (*BankAccount, error) {
	var updated *BankAccount

	err := s.transactor.WithinTx(ctx, func(repos Repositories) error {
		currentCustomer, err := repos.Customers.GetByID(ctx, customerID, access.Scope{CompanyID: companyID})
		if err != nil {
			return err
		}

		if currentCustomer.State == StateArchived {
			return ErrArchived
		}

		current, err := repos.Customers.GetBankAccountByID(ctx, companyID, id, customerID)
		if err != nil {
			return err
		}

		before := *current
		if err := current.ApplyUpdate(input, s.now()); err != nil {
			return err
		}
		if *current == before && input.ExpectedUpdatedAt == nil {
			updated = current
			return nil
		}

		updated, err = repos.Customers.UpdateBankAccount(ctx, companyID, current, input.ExpectedUpdatedAt)
		if err != nil {
			return err
		}

		entry, err := newBankAccountUpdatedEntry(companyID, &before, updated, actor, updated.UpdatedAt)
		if err != nil {
			return err
		}

		return recordAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *Service) CloseBankAccount(ctx context.Context, actor audit.Actor, companyID, id, customerID uuid.UUID) (*BankAccount, error) {
	var closed *BankAccount

	err := s.transactor.WithinTx(ctx, func(repos Repositories) error {
		currentCustomer, err := repos.Customers.GetByID(ctx, customerID, access.Scope{CompanyID: companyID})
		if err != nil {
			return err
		}

		if currentCustomer.State == StateArchived {
			return ErrArchived
		}

		a, err := repos.Customers.GetBankAccountByID(ctx, companyID, id, customerID)
		if err != nil {
			return err
		}

		before := *a
		if err := a.Close(s.now()); err != nil {
			return err
		}

		closed, err = repos.Customers.CloseBankAccount(ctx, companyID, a.ID, a.CustomerID, a.ValidTo)
		if err != nil {
			return err
		}

		entry, err := newBankAccountClosedEntry(companyID, &before, closed, actor, closed.UpdatedAt)
		if err != nil {
			return err
		}

		return recordAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return closed, nil
}

func newCustomerStateEntry(from, to State, actor audit.Actor, updated *Customer) (*audit.Entry, error) {
	if to == StateArchived {
		return newCustomerArchivedEntry(updated.CompanyID, updated.ID, from, to, actor, updated.UpdatedAt)
	}

	return newCustomerStateChangedEntry(updated.CompanyID, updated.ID, from, to, actor, updated.UpdatedAt)
}

func recordAudit(ctx context.Context, recorder AuditRecorder, entry *audit.Entry) error {
	if entry == nil {
		return nil
	}

	if _, err := recorder.Create(ctx, entry); err != nil {
		return fmt.Errorf("record audit entry: %w", err)
	}

	return nil
}
