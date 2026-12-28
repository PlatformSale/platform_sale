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
	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

const (
	customersEmailKey = "customers_business_line_email_key"
	customersTaxIDKey = "customers_business_line_tax_id_key"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) queries() *Queries {
	return New(r.pool)
}

func (r *Repository) Create(ctx context.Context, c *customer.Customer) (*customer.Customer, error) {
	var created *customer.Customer

	err := platformpostgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := New(tx)

		belongs, err := q.BusinessLineBelongsToCompany(ctx, BusinessLineBelongsToCompanyParams{
			ID:        c.BusinessLineID,
			CompanyID: c.CompanyID,
		})
		if err != nil {
			return fmt.Errorf("check business line: %w", err)
		}
		if !belongs {
			return customer.ErrInvalidBusinessLineID
		}

		row, err := q.CreateCustomer(ctx, CreateCustomerParams{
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
			return mapCustomerWriteError(err)
		}

		result := toCustomerDomain(row)
		created = &result

		switch c.Kind {
		case customer.KindCompany:
			if c.Company == nil {
				return customer.ErrInvalidKind
			}

			_, err := q.CreateCompanyDetails(ctx, CreateCompanyDetailsParams{
				ID:                 row.ID,
				LegalName:          c.Company.LegalName,
				LegalNameShort:     textParam(c.Company.LegalNameShort),
				RegistrationNumber: textParam(c.Company.RegistrationNumber),
				CountryCode:        textParam(c.Company.CountryCode),
			})
			if err != nil {
				return fmt.Errorf("create company details: %w", err)
			}

			created.Company = &customer.CompanyDetails{
				LegalName:          c.Company.LegalName,
				LegalNameShort:     c.Company.LegalNameShort,
				RegistrationNumber: c.Company.RegistrationNumber,
				CountryCode:        c.Company.CountryCode,
			}
		case customer.KindIndividual:
			if c.Individual == nil {
				return customer.ErrInvalidKind
			}

			_, err := q.CreateIndividualDetails(ctx, CreateIndividualDetailsParams{
				ID:         row.ID,
				FirstName:  c.Individual.FirstName,
				LastName:   c.Individual.LastName,
				MiddleName: textParam(c.Individual.MiddleName),
				BirthDate:  dateParam(c.Individual.BirthDate),
			})
			if err != nil {
				return fmt.Errorf("create individual details: %w", err)
			}

			created.Individual = &customer.IndividualDetails{
				FirstName:  c.Individual.FirstName,
				LastName:   c.Individual.LastName,
				MiddleName: c.Individual.MiddleName,
				BirthDate:  c.Individual.BirthDate,
			}
		default:
			return customer.ErrInvalidKind
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (r *Repository) GetByID(ctx context.Context, id, companyID uuid.UUID) (*customer.Customer, error) {
	row, err := r.queries().GetCustomerByID(ctx, GetCustomerByIDParams{ID: id, CompanyID: companyID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, customer.ErrNotFound
		}

		return nil, fmt.Errorf("get customer by id: %w", err)
	}

	result := toCustomerDomain(row)
	if err := loadDetails(ctx, r.queries(), &result); err != nil {
		return nil, err
	}

	return &result, nil
}

func (r *Repository) ListByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID, limit, offset int) ([]customer.Customer, error) {
	if err := pagination.Validate(limit, offset); err != nil {
		return nil, fmt.Errorf("%w: %v", customer.ErrInvalidPagination, err)
	}

	rows, err := r.queries().ListCustomersByBusinessLine(ctx, ListCustomersByBusinessLineParams{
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
	count, err := r.queries().CountCustomersByBusinessLine(ctx, CountCustomersByBusinessLineParams{
		CompanyID:      companyID,
		BusinessLineID: businessLineID,
	})
	if err != nil {
		return 0, fmt.Errorf("count customers by business line: %w", err)
	}

	return count, nil
}

func (r *Repository) UpdateState(ctx context.Context, id, companyID uuid.UUID, currentState, nextState customer.State, updatedAt time.Time) (*customer.Customer, error) {
	row, err := r.queries().UpdateCustomerState(ctx, UpdateCustomerStateParams{
		State:     string(nextState),
		UpdatedAt: updatedAt,
		ID:        id,
		CompanyID: companyID,
		State_2:   string(currentState),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if _, getErr := r.queries().GetCustomerByID(ctx, GetCustomerByIDParams{ID: id, CompanyID: companyID}); getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, customer.ErrNotFound
				}

				return nil, fmt.Errorf("get customer by id: %w", getErr)
			}

			return nil, customer.ErrStateConflict
		}

		return nil, fmt.Errorf("update customer state: %w", err)
	}

	result := toCustomerDomain(row)
	return &result, nil
}

func (r *Repository) CreateBankAccount(ctx context.Context, companyID uuid.UUID, a *customer.BankAccount) (*customer.BankAccount, error) {
	row, err := r.queries().CreateBankAccount(ctx, CreateBankAccountParams{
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
			return nil, customer.ErrNotFound
		}

		return nil, fmt.Errorf("create bank account: %w", err)
	}

	created := toBankAccountDomain(row)
	return &created, nil
}

func (r *Repository) GetBankAccountByID(ctx context.Context, companyID, id, customerID uuid.UUID) (*customer.BankAccount, error) {
	row, err := r.queries().GetBankAccountByID(ctx, GetBankAccountByIDParams{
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
	rows, err := r.queries().ListBankAccountsByCustomer(ctx, ListBankAccountsByCustomerParams{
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

func (r *Repository) CloseBankAccount(ctx context.Context, companyID, id, customerID uuid.UUID, validTo time.Time) (*customer.BankAccount, error) {
	row, err := r.queries().CloseBankAccount(ctx, CloseBankAccountParams{
		ValidTo:    timestamptzParam(validTo),
		UpdatedAt:  validTo,
		ID:         id,
		CustomerID: customerID,
		CompanyID:  companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if _, getErr := r.queries().GetBankAccountByID(ctx, GetBankAccountByIDParams{
				ID:         id,
				CustomerID: customerID,
				CompanyID:  companyID,
			}); getErr != nil {
				if errors.Is(getErr, pgx.ErrNoRows) {
					return nil, customer.ErrBankAccountNotFound
				}

				return nil, fmt.Errorf("get bank account by id: %w", getErr)
			}

			return nil, customer.ErrBankAccountStateConflict
		}

		return nil, fmt.Errorf("close bank account: %w", err)
	}

	result := toBankAccountDomain(row)
	return &result, nil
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

func mapCustomerWriteError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgerrcode.UniqueViolation {
		return fmt.Errorf("create customer: %w", err)
	}

	switch pgErr.ConstraintName {
	case customersEmailKey:
		return customer.ErrEmailTaken
	case customersTaxIDKey:
		return customer.ErrTaxIDTaken
	default:
		return fmt.Errorf("create customer: %w", err)
	}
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
