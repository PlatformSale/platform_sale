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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PlatformSale/platform_sale/internal/customer"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

const (
	customersEmailKey = "customers_business_line_email_key"
	customersTaxIDKey = "customers_business_line_tax_id_key"
)

type Repository struct {
	queries *Queries
	pool    *pgxpool.Pool
}

func NewRepository(db DBTX) *Repository {
	repo := &Repository{
		queries: New(db),
	}
	if pool, ok := db.(*pgxpool.Pool); ok {
		repo.pool = pool
	}

	return repo
}

func (r *Repository) withinTx(ctx context.Context, fn func(repo *Repository) error) error {
	if r.pool == nil {
		return fn(r)
	}

	return platformpostgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&Repository{queries: New(tx)})
	})
}

func (r *Repository) Create(ctx context.Context, c *customer.Customer) (*customer.Customer, error) {
	var created *customer.Customer
	err := r.withinTx(ctx, func(repo *Repository) error {
		var err error
		created, err = repo.create(ctx, c)
		return err
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (r *Repository) create(ctx context.Context, c *customer.Customer) (*customer.Customer, error) {
	belongs, err := r.queries.BusinessLineBelongsToCompany(ctx, BusinessLineBelongsToCompanyParams{
		ID:        c.BusinessLineID,
		CompanyID: c.CompanyID,
	})
	if err != nil {
		return nil, fmt.Errorf("check business line: %w", err)
	}
	if !belongs {
		return nil, customer.ErrInvalidBusinessLineID
	}

	row, err := r.queries.CreateCustomer(ctx, CreateCustomerParams{
		CompanyID:      c.CompanyID,
		BusinessLineID: c.BusinessLineID,
		Kind:           string(c.Kind),
		Name:           c.Name,
		Email:          textParam(c.Email),
		TaxID:          textParam(c.TaxID),
		State:          string(c.State),
		CreatedAt:      c.CreatedAt,
		UpdatedAt:      c.UpdatedAt,
	})
	if err != nil {
		return nil, mapCustomerWriteError(err)
	}

	result := toCustomerDomain(row)
	created := &result

	if err := createDetails(ctx, r.queries, row.ID, c); err != nil {
		return nil, err
	}

	copyDetails(created, c)

	return created, nil
}

func copyDetails(dst, src *customer.Customer) {
	switch src.Kind {
	case customer.KindCompany:
		if src.Company != nil {
			dst.Company = &customer.CompanyDetails{
				LegalName:          src.Company.LegalName,
				LegalNameShort:     src.Company.LegalNameShort,
				RegistrationNumber: src.Company.RegistrationNumber,
				CountryCode:        src.Company.CountryCode,
			}
		}
	case customer.KindIndividual:
		if src.Individual != nil {
			dst.Individual = &customer.IndividualDetails{
				FirstName:  src.Individual.FirstName,
				LastName:   src.Individual.LastName,
				MiddleName: src.Individual.MiddleName,
				BirthDate:  src.Individual.BirthDate,
			}
		}
	}
}

func createDetails(ctx context.Context, q *Queries, customerID uuid.UUID, c *customer.Customer) error {
	switch c.Kind {
	case customer.KindCompany:
		if c.Company == nil {
			return customer.ErrInvalidKind
		}

		_, err := q.CreateCompanyDetails(ctx, CreateCompanyDetailsParams{
			ID:                 customerID,
			LegalName:          c.Company.LegalName,
			LegalNameShort:     textParam(c.Company.LegalNameShort),
			RegistrationNumber: textParam(c.Company.RegistrationNumber),
			CountryCode:        textParam(c.Company.CountryCode),
		})
		if err != nil {
			return fmt.Errorf("create company details: %w", err)
		}
	case customer.KindIndividual:
		if c.Individual == nil {
			return customer.ErrInvalidKind
		}

		_, err := q.CreateIndividualDetails(ctx, CreateIndividualDetailsParams{
			ID:         customerID,
			FirstName:  c.Individual.FirstName,
			LastName:   c.Individual.LastName,
			MiddleName: textParam(c.Individual.MiddleName),
			BirthDate:  dateParam(c.Individual.BirthDate),
		})
		if err != nil {
			return fmt.Errorf("create individual details: %w", err)
		}
	default:
		return customer.ErrInvalidKind
	}

	return nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID, scope access.Scope) (*customer.Customer, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}

	var (
		row Customer
		err error
	)
	if scope.BusinessLineID != nil {
		row, err = r.queries.GetCustomerByIDForBusinessLine(ctx, GetCustomerByIDForBusinessLineParams{
			ID:             id,
			CompanyID:      scope.CompanyID,
			BusinessLineID: *scope.BusinessLineID,
		})
	} else {
		row, err = r.queries.GetCustomerByID(ctx, GetCustomerByIDParams{ID: id, CompanyID: scope.CompanyID})
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, customer.ErrNotFound
		}

		return nil, fmt.Errorf("get customer by id: %w", err)
	}

	result := toCustomerDomain(row)
	if err := loadDetails(ctx, r.queries, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

func (r *Repository) Update(ctx context.Context, c *customer.Customer, expectedUpdatedAt *time.Time) (*customer.Customer, error) {
	var updated *customer.Customer
	err := r.withinTx(ctx, func(repo *Repository) error {
		var err error
		updated, err = repo.update(ctx, c, expectedUpdatedAt)
		return err
	})
	if err != nil {
		return nil, err
	}

	return updated, nil
}

func (r *Repository) update(ctx context.Context, c *customer.Customer, expectedUpdatedAt *time.Time) (*customer.Customer, error) {
	var expected pgtype.Timestamptz
	if expectedUpdatedAt != nil {
		expected = timestamptzParam(*expectedUpdatedAt)
	}

	row, err := r.queries.UpdateCustomer(ctx, UpdateCustomerParams{
		Name:              c.Name,
		Email:             textParam(c.Email),
		TaxID:             textParam(c.TaxID),
		UpdatedAt:         c.UpdatedAt,
		ID:                c.ID,
		CompanyID:         c.CompanyID,
		ExpectedUpdatedAt: expected,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			row, getErr := r.queries.GetCustomerByID(ctx, GetCustomerByIDParams{ID: c.ID, CompanyID: c.CompanyID})
			if getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, customer.ErrNotFound
				}

				return nil, fmt.Errorf("get customer by id: %w", getErr)
			}

			if row.State == string(customer.StateArchived) {
				return nil, customer.ErrArchived
			}

			return nil, customer.ErrUpdateConflict
		}

		return nil, mapCustomerWriteError(err)
	}

	result := toCustomerDomain(row)
	updated := &result

	if err := updateDetails(ctx, r.queries, row.ID, c); err != nil {
		return nil, err
	}

	copyDetails(updated, c)

	return updated, nil
}

func updateDetails(ctx context.Context, q *Queries, customerID uuid.UUID, c *customer.Customer) error {
	switch c.Kind {
	case customer.KindCompany:
		if c.Company == nil {
			return customer.ErrInvalidKind
		}

		_, err := q.UpdateCompanyDetails(ctx, UpdateCompanyDetailsParams{
			ID:                 customerID,
			LegalName:          c.Company.LegalName,
			LegalNameShort:     textParam(c.Company.LegalNameShort),
			RegistrationNumber: textParam(c.Company.RegistrationNumber),
			CountryCode:        textParam(c.Company.CountryCode),
		})
		if err != nil {
			return fmt.Errorf("update company details: %w", err)
		}
	case customer.KindIndividual:
		if c.Individual == nil {
			return customer.ErrInvalidKind
		}

		_, err := q.UpdateIndividualDetails(ctx, UpdateIndividualDetailsParams{
			ID:         customerID,
			FirstName:  c.Individual.FirstName,
			LastName:   c.Individual.LastName,
			MiddleName: textParam(c.Individual.MiddleName),
			BirthDate:  dateParam(c.Individual.BirthDate),
		})
		if err != nil {
			return fmt.Errorf("update individual details: %w", err)
		}
	default:
		return customer.ErrInvalidKind
	}

	return nil
}

func (r *Repository) ListByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID, limit, offset int) ([]customer.Customer, error) {
	if err := pagination.Validate(limit, offset); err != nil {
		return nil, fmt.Errorf("%w: %v", customer.ErrInvalidPagination, err)
	}

	rows, err := r.queries.ListCustomersByBusinessLine(ctx, ListCustomersByBusinessLineParams{
		CompanyID:      companyID,
		BusinessLineID: businessLineID,
		Limit:          int32(limit),
		Offset:         int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("list customers by business line: %w", err)
	}

	customers := make([]customer.Customer, 0, len(rows))
	for _, row := range rows {
		customers = append(customers, toCustomerDomain(row))
	}

	return customers, nil
}

func (r *Repository) CountByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID) (int64, error) {
	count, err := r.queries.CountCustomersByBusinessLine(ctx, CountCustomersByBusinessLineParams{
		CompanyID:      companyID,
		BusinessLineID: businessLineID,
	})
	if err != nil {
		return 0, fmt.Errorf("count customers by business line: %w", err)
	}

	return count, nil
}

func (r *Repository) UpdateState(ctx context.Context, id, companyID uuid.UUID, currentState, nextState customer.State, updatedAt time.Time) (*customer.Customer, error) {
	row, err := r.queries.UpdateCustomerState(ctx, UpdateCustomerStateParams{
		State:     string(nextState),
		UpdatedAt: updatedAt,
		ID:        id,
		CompanyID: companyID,
		State_2:   string(currentState),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if _, getErr := r.queries.GetCustomerByID(ctx, GetCustomerByIDParams{ID: id, CompanyID: companyID}); getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, customer.ErrNotFound
				}

				return nil, fmt.Errorf("get customer by id: %w", getErr)
			}

			return nil, customer.ErrStateConflict
		}

		if mapped := mapCustomerUniqueViolation(err); mapped != nil {
			return nil, mapped
		}

		return nil, fmt.Errorf("update customer state: %w", err)
	}

	result := toCustomerDomain(row)
	if err := loadDetails(ctx, r.queries, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

func (r *Repository) CreateBankAccount(ctx context.Context, companyID uuid.UUID, a *customer.BankAccount) (*customer.BankAccount, error) {
	row, err := r.queries.CreateBankAccount(ctx, CreateBankAccountParams{
		CustomerID:           a.CustomerID,
		CompanyID:            companyID,
		Label:                textParam(a.Label),
		BankName:             a.BankName,
		BankIdentifier:       textParam(a.BankIdentifier),
		AccountNumber:        a.AccountNumber,
		Iban:                 textParam(a.IBAN),
		CorrespondentAccount: textParam(a.CorrespondentAccount),
		CurrencyCode:         a.CurrencyCode,
		State:                string(a.State),
		ValidFrom:            a.ValidFrom,
		ValidTo:              timestamptzParam(a.ValidTo),
		CreatedAt:            a.CreatedAt,
		UpdatedAt:            a.UpdatedAt,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			row, getErr := r.queries.GetCustomerByID(ctx, GetCustomerByIDParams{ID: a.CustomerID, CompanyID: companyID})
			if getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, customer.ErrNotFound
				}

				return nil, fmt.Errorf("get customer by id: %w", getErr)
			}

			if row.State == string(customer.StateArchived) {
				return nil, customer.ErrArchived
			}

			return nil, customer.ErrNotFound
		}

		return nil, fmt.Errorf("create bank account: %w", err)
	}

	created := toBankAccountDomain(row)
	return &created, nil
}

func (r *Repository) GetBankAccountByID(ctx context.Context, companyID, id, customerID uuid.UUID) (*customer.BankAccount, error) {
	row, err := r.queries.GetBankAccountByID(ctx, GetBankAccountByIDParams{
		ID:         id,
		CustomerID: customerID,
		CompanyID:  companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, customer.ErrBankAccountNotFound
		}

		return nil, fmt.Errorf("get bank account by id: %w", err)
	}

	result := toBankAccountDomain(row)
	return &result, nil
}

func (r *Repository) ListBankAccounts(ctx context.Context, companyID, customerID uuid.UUID) ([]customer.BankAccount, error) {
	rows, err := r.queries.ListBankAccountsByCustomer(ctx, ListBankAccountsByCustomerParams{
		CustomerID: customerID,
		CompanyID:  companyID,
	})
	if err != nil {
		return nil, fmt.Errorf("list bank accounts by customer: %w", err)
	}

	accounts := make([]customer.BankAccount, 0, len(rows))
	for _, row := range rows {
		accounts = append(accounts, toBankAccountDomain(row))
	}

	return accounts, nil
}

func (r *Repository) UpdateBankAccount(ctx context.Context, companyID uuid.UUID, a *customer.BankAccount, expectedUpdatedAt *time.Time) (*customer.BankAccount, error) {
	var expected pgtype.Timestamptz
	if expectedUpdatedAt != nil {
		expected = timestamptzParam(*expectedUpdatedAt)
	}

	row, err := r.queries.UpdateBankAccount(ctx, UpdateBankAccountParams{
		Label:                textParam(a.Label),
		BankName:             a.BankName,
		BankIdentifier:       textParam(a.BankIdentifier),
		AccountNumber:        a.AccountNumber,
		Iban:                 textParam(a.IBAN),
		CorrespondentAccount: textParam(a.CorrespondentAccount),
		CurrencyCode:         a.CurrencyCode,
		UpdatedAt:            a.UpdatedAt,
		ID:                   a.ID,
		CustomerID:           a.CustomerID,
		CompanyID:            companyID,
		ExpectedUpdatedAt:    expected,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			found, getErr := r.queries.GetBankAccountByID(ctx, GetBankAccountByIDParams{
				ID:         a.ID,
				CustomerID: a.CustomerID,
				CompanyID:  companyID,
			})
			if getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, customer.ErrBankAccountNotFound
				}

				return nil, fmt.Errorf("get bank account by id: %w", getErr)
			}

			customerRow, customerErr := r.queries.GetCustomerByID(ctx, GetCustomerByIDParams{ID: a.CustomerID, CompanyID: companyID})
			if customerErr != nil {
				if errors.Is(customerErr, pgx.ErrNoRows) {
					return nil, customer.ErrBankAccountNotFound
				}

				return nil, fmt.Errorf("get customer by id: %w", customerErr)
			}

			if customerRow.State == string(customer.StateArchived) {
				return nil, customer.ErrArchived
			}

			if customer.BankAccountState(found.State) != customer.BankAccountStateActive {
				return nil, customer.ErrInvalidBankAccountState
			}

			return nil, customer.ErrBankAccountUpdateConflict
		}

		return nil, fmt.Errorf("update bank account: %w", err)
	}

	result := toBankAccountDomain(row)
	return &result, nil
}

func (r *Repository) CloseBankAccount(ctx context.Context, companyID, id, customerID uuid.UUID, validTo time.Time) (*customer.BankAccount, error) {
	row, err := r.queries.CloseBankAccount(ctx, CloseBankAccountParams{
		ValidTo:    timestamptzParam(validTo),
		UpdatedAt:  validTo,
		ID:         id,
		CustomerID: customerID,
		CompanyID:  companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if _, getErr := r.queries.GetBankAccountByID(ctx, GetBankAccountByIDParams{
				ID:         id,
				CustomerID: customerID,
				CompanyID:  companyID,
			}); getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, customer.ErrBankAccountNotFound
				}

				return nil, fmt.Errorf("get bank account by id: %w", getErr)
			}

			customerRow, customerErr := r.queries.GetCustomerByID(ctx, GetCustomerByIDParams{ID: customerID, CompanyID: companyID})
			if customerErr != nil {
				if errors.Is(customerErr, pgx.ErrNoRows) {
					return nil, customer.ErrBankAccountNotFound
				}

				return nil, fmt.Errorf("get customer by id: %w", customerErr)
			}

			if customerRow.State == string(customer.StateArchived) {
				return nil, customer.ErrArchived
			}

			return nil, customer.ErrBankAccountStateConflict
		}

		return nil, fmt.Errorf("close bank account: %w", err)
	}

	result := toBankAccountDomain(row)
	return &result, nil
}

// CloseActiveBankAccountsByCustomer closes every active bank account of the
// customer as of closedAt and returns the closed accounts. It runs a single
// UPDATE without its own transaction wrapper so it can join a caller-managed
// transaction through the customer transactor.
func (r *Repository) CloseActiveBankAccountsByCustomer(ctx context.Context, companyID, customerID uuid.UUID, closedAt time.Time) ([]customer.BankAccount, error) {
	rows, err := r.queries.CloseActiveBankAccountsByCustomer(ctx, CloseActiveBankAccountsByCustomerParams{
		ValidTo:    timestamptzParam(closedAt),
		CustomerID: customerID,
		CompanyID:  companyID,
	})
	if err != nil {
		return nil, fmt.Errorf("close active bank accounts by customer: %w", err)
	}

	accounts := make([]customer.BankAccount, 0, len(rows))
	for _, row := range rows {
		accounts = append(accounts, toBankAccountDomain(row))
	}

	return accounts, nil
}

func loadDetails(ctx context.Context, q *Queries, c *customer.Customer) error {
	switch c.Kind {
	case customer.KindCompany:
		row, err := q.GetCompanyDetailsByID(ctx, c.ID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return customer.ErrNotFound
			}

			return fmt.Errorf("get company details: %w", err)
		}

		c.Company = &customer.CompanyDetails{
			LegalName:          row.LegalName,
			LegalNameShort:     textValue(row.LegalNameShort),
			RegistrationNumber: textValue(row.RegistrationNumber),
			CountryCode:        textValue(row.CountryCode),
		}
	case customer.KindIndividual:
		row, err := q.GetIndividualDetailsByID(ctx, c.ID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return customer.ErrNotFound
			}

			return fmt.Errorf("get individual details: %w", err)
		}

		c.Individual = &customer.IndividualDetails{
			FirstName:  row.FirstName,
			LastName:   row.LastName,
			MiddleName: textValue(row.MiddleName),
			BirthDate:  dateValue(row.BirthDate),
		}
	default:
		return customer.ErrInvalidKind
	}

	return nil
}

// mapCustomerUniqueViolation maps unique violations on the customers email and
// tax id indexes to domain errors and returns nil for any other error.
func mapCustomerUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgerrcode.UniqueViolation {
		return nil
	}

	switch pgErr.ConstraintName {
	case customersEmailKey:
		return customer.ErrEmailTaken
	case customersTaxIDKey:
		return customer.ErrTaxIDTaken
	default:
		return nil
	}
}

func mapCustomerWriteError(err error) error {
	if mapped := mapCustomerUniqueViolation(err); mapped != nil {
		return mapped
	}

	return fmt.Errorf("create customer: %w", err)
}

func toCustomerDomain(row Customer) customer.Customer {
	return customer.Customer{
		ID:             row.ID,
		CompanyID:      row.CompanyID,
		BusinessLineID: row.BusinessLineID,
		Kind:           customer.Kind(row.Kind),
		Name:           row.Name,
		Email:          textValue(row.Email),
		TaxID:          textValue(row.TaxID),
		State:          customer.State(row.State),
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func toBankAccountDomain(row BankAccount) customer.BankAccount {
	return customer.BankAccount{
		ID:                   row.ID,
		CustomerID:           row.CustomerID,
		Label:                textValue(row.Label),
		BankName:             row.BankName,
		BankIdentifier:       textValue(row.BankIdentifier),
		AccountNumber:        row.AccountNumber,
		IBAN:                 textValue(row.Iban),
		CorrespondentAccount: textValue(row.CorrespondentAccount),
		CurrencyCode:         row.CurrencyCode,
		State:                customer.BankAccountState(row.State),
		ValidFrom:            row.ValidFrom,
		ValidTo:              timestamptzValue(row.ValidTo),
		CreatedAt:            row.CreatedAt,
		UpdatedAt:            row.UpdatedAt,
	}
}

func textParam(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}

	return pgtype.Text{String: value, Valid: true}
}

func textValue(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}

	return value.String
}

func dateParam(value time.Time) pgtype.Date {
	if value.IsZero() {
		return pgtype.Date{}
	}

	return pgtype.Date{Time: value, Valid: true}
}

func dateValue(value pgtype.Date) time.Time {
	if !value.Valid {
		return time.Time{}
	}

	return value.Time
}

func timestamptzParam(value time.Time) pgtype.Timestamptz {
	if value.IsZero() {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{Time: value, Valid: true}
}

func timestamptzValue(value pgtype.Timestamptz) time.Time {
	if !value.Valid {
		return time.Time{}
	}

	return value.Time
}
