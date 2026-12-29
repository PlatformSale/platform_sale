package customer

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	platformemail "github.com/PlatformSale/platform_sale/internal/platform/email"
	platformname "github.com/PlatformSale/platform_sale/internal/platform/name"
)

const (
	MaxTaxIDLength        = 64
	MaxCountryCodeLength  = 2
	MaxCurrencyCodeLength = 3
)

type Customer struct {
	ID             uuid.UUID
	CompanyID      uuid.UUID
	BusinessLineID uuid.UUID
	Kind           Kind
	Name           string
	Email          string
	TaxID          string
	State          State
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Company        *CompanyDetails
	Individual     *IndividualDetails
}

type CompanyDetails struct {
	LegalName          string
	LegalNameShort     string
	RegistrationNumber string
	CountryCode        string
}

type IndividualDetails struct {
	FirstName  string
	LastName   string
	MiddleName string
	BirthDate  time.Time
}

type CreateCompanyInput struct {
	CompanyID          uuid.UUID
	BusinessLineID     uuid.UUID
	Name               string
	Email              string
	TaxID              string
	LegalName          string
	LegalNameShort     string
	RegistrationNumber string
	CountryCode        string
}

type CreateIndividualInput struct {
	CompanyID      uuid.UUID
	BusinessLineID uuid.UUID
	Name           string
	Email          string
	TaxID          string
	FirstName      string
	LastName       string
	MiddleName     string
	BirthDate      time.Time
}

type normalizedCompanyFields struct {
	name               string
	email              string
	taxID              string
	legalName          string
	legalNameShort     string
	registrationNumber string
	countryCode        string
}

func normalizeCompanyFields(name, email, taxID, legalName, legalNameShort, registrationNumber, countryCode string) (normalizedCompanyFields, error) {
	normalizedLegalName, err := NormalizeName(legalName)
	if err != nil {
		return normalizedCompanyFields{}, err
	}

	normalizedLegalNameShort, err := NormalizeOptionalName(legalNameShort)
	if err != nil {
		return normalizedCompanyFields{}, err
	}

	resolvedName, err := resolveCompanyName(name, normalizedLegalName, normalizedLegalNameShort)
	if err != nil {
		return normalizedCompanyFields{}, err
	}

	normalizedEmail, err := NormalizeOptionalEmail(email)
	if err != nil {
		return normalizedCompanyFields{}, err
	}

	normalizedTaxID, err := NormalizeTaxID(taxID)
	if err != nil {
		return normalizedCompanyFields{}, err
	}

	normalizedCountryCode, err := NormalizeCountryCode(countryCode)
	if err != nil {
		return normalizedCompanyFields{}, err
	}

	normalizedRegistrationNumber, err := NormalizeRegistrationNumber(registrationNumber)
	if err != nil {
		return normalizedCompanyFields{}, err
	}

	return normalizedCompanyFields{
		name:               resolvedName,
		email:              normalizedEmail,
		taxID:              normalizedTaxID,
		legalName:          normalizedLegalName,
		legalNameShort:     normalizedLegalNameShort,
		registrationNumber: normalizedRegistrationNumber,
		countryCode:        normalizedCountryCode,
	}, nil
}

func (f normalizedCompanyFields) details() *CompanyDetails {
	return &CompanyDetails{
		LegalName:          f.legalName,
		LegalNameShort:     f.legalNameShort,
		RegistrationNumber: f.registrationNumber,
		CountryCode:        f.countryCode,
	}
}

type normalizedIndividualFields struct {
	name       string
	email      string
	taxID      string
	firstName  string
	lastName   string
	middleName string
	birthDate  time.Time
}

func normalizeIndividualFields(name, email, taxID, firstName, lastName, middleName string, birthDate time.Time) (normalizedIndividualFields, error) {
	normalizedFirstName, err := NormalizeName(firstName)
	if err != nil {
		return normalizedIndividualFields{}, err
	}

	normalizedLastName, err := NormalizeName(lastName)
	if err != nil {
		return normalizedIndividualFields{}, err
	}

	normalizedMiddleName, err := NormalizeOptionalName(middleName)
	if err != nil {
		return normalizedIndividualFields{}, err
	}

	resolvedName, err := resolveIndividualName(name, normalizedFirstName, normalizedMiddleName, normalizedLastName)
	if err != nil {
		return normalizedIndividualFields{}, err
	}

	normalizedEmail, err := NormalizeOptionalEmail(email)
	if err != nil {
		return normalizedIndividualFields{}, err
	}

	normalizedTaxID, err := NormalizeTaxID(taxID)
	if err != nil {
		return normalizedIndividualFields{}, err
	}

	return normalizedIndividualFields{
		name:       resolvedName,
		email:      normalizedEmail,
		taxID:      normalizedTaxID,
		firstName:  normalizedFirstName,
		lastName:   normalizedLastName,
		middleName: normalizedMiddleName,
		birthDate:  birthDate.UTC(),
	}, nil
}

func (f normalizedIndividualFields) details() *IndividualDetails {
	return &IndividualDetails{
		FirstName:  f.firstName,
		LastName:   f.lastName,
		MiddleName: f.middleName,
		BirthDate:  f.birthDate,
	}
}

func NewCompanyCustomer(input CreateCompanyInput, now time.Time) (*Customer, error) {
	if input.CompanyID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidCompanyID)
	}
	if input.BusinessLineID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidBusinessLineID)
	}

	fields, err := normalizeCompanyFields(
		input.Name,
		input.Email,
		input.TaxID,
		input.LegalName,
		input.LegalNameShort,
		input.RegistrationNumber,
		input.CountryCode,
	)
	if err != nil {
		return nil, err
	}

	now = now.UTC()

	return &Customer{
		CompanyID:      input.CompanyID,
		BusinessLineID: input.BusinessLineID,
		Kind:           KindCompany,
		Name:           fields.name,
		Email:          fields.email,
		TaxID:          fields.taxID,
		State:          StateActive,
		CreatedAt:      now,
		UpdatedAt:      now,
		Company:        fields.details(),
	}, nil
}

func NewIndividualCustomer(input CreateIndividualInput, now time.Time) (*Customer, error) {
	if input.CompanyID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidCompanyID)
	}
	if input.BusinessLineID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidBusinessLineID)
	}

	fields, err := normalizeIndividualFields(
		input.Name,
		input.Email,
		input.TaxID,
		input.FirstName,
		input.LastName,
		input.MiddleName,
		input.BirthDate,
	)
	if err != nil {
		return nil, err
	}

	now = now.UTC()

	return &Customer{
		CompanyID:      input.CompanyID,
		BusinessLineID: input.BusinessLineID,
		Kind:           KindIndividual,
		Name:           fields.name,
		Email:          fields.email,
		TaxID:          fields.taxID,
		State:          StateActive,
		CreatedAt:      now,
		UpdatedAt:      now,
		Individual:     fields.details(),
	}, nil
}

type UpdateCompanyInput struct {
	Name               *string
	Email              *string
	TaxID              *string
	LegalName          *string
	LegalNameShort     *string
	RegistrationNumber *string
	CountryCode        *string
	ExpectedUpdatedAt  *time.Time
}

type UpdateIndividualInput struct {
	Name              *string
	Email             *string
	TaxID             *string
	FirstName         *string
	LastName          *string
	MiddleName        *string
	BirthDate         *time.Time
	ExpectedUpdatedAt *time.Time
}

func (c *Customer) ApplyCompanyUpdate(input UpdateCompanyInput, now time.Time) error {
	if c.Kind != KindCompany {
		return fmt.Errorf("%w: company update for %s", ErrInvalidKind, c.Kind)
	}

	details := CompanyDetails{}
	if c.Company != nil {
		details = *c.Company
	}

	if input.LegalName != nil {
		value, err := NormalizeName(*input.LegalName)
		if err != nil {
			return err
		}
		details.LegalName = value
	}

	if input.LegalNameShort != nil {
		value, err := NormalizeOptionalName(*input.LegalNameShort)
		if err != nil {
			return err
		}
		details.LegalNameShort = value
	}

	if input.RegistrationNumber != nil {
		value, err := NormalizeRegistrationNumber(*input.RegistrationNumber)
		if err != nil {
			return err
		}
		details.RegistrationNumber = value
	}

	if input.CountryCode != nil {
		value, err := NormalizeCountryCode(*input.CountryCode)
		if err != nil {
			return err
		}
		details.CountryCode = value
	}

	email := c.Email
	if input.Email != nil {
		value, err := NormalizeOptionalEmail(*input.Email)
		if err != nil {
			return err
		}
		email = value
	}

	taxID := c.TaxID
	if input.TaxID != nil {
		value, err := NormalizeTaxID(*input.TaxID)
		if err != nil {
			return err
		}
		taxID = value
	}

	name := c.Name
	if input.Name != nil {
		value, err := resolveCompanyName(*input.Name, details.LegalName, details.LegalNameShort)
		if err != nil {
			return err
		}
		name = value
	}

	changed := name != c.Name ||
		email != c.Email ||
		taxID != c.TaxID ||
		c.Company == nil ||
		details != *c.Company
	if !changed {
		return nil
	}

	c.Name = name
	c.Email = email
	c.TaxID = taxID
	c.Company = &details
	c.UpdatedAt = now.UTC()

	return nil
}

func (c *Customer) ApplyIndividualUpdate(input UpdateIndividualInput, now time.Time) error {
	if c.Kind != KindIndividual {
		return fmt.Errorf("%w: individual update for %s", ErrInvalidKind, c.Kind)
	}

	details := IndividualDetails{}
	if c.Individual != nil {
		details = *c.Individual
	}

	if input.FirstName != nil {
		value, err := NormalizeName(*input.FirstName)
		if err != nil {
			return err
		}
		details.FirstName = value
	}

	if input.LastName != nil {
		value, err := NormalizeName(*input.LastName)
		if err != nil {
			return err
		}
		details.LastName = value
	}

	if input.MiddleName != nil {
		value, err := NormalizeOptionalName(*input.MiddleName)
		if err != nil {
			return err
		}
		details.MiddleName = value
	}

	if input.BirthDate != nil {
		details.BirthDate = input.BirthDate.UTC()
	}

	email := c.Email
	if input.Email != nil {
		value, err := NormalizeOptionalEmail(*input.Email)
		if err != nil {
			return err
		}
		email = value
	}

	taxID := c.TaxID
	if input.TaxID != nil {
		value, err := NormalizeTaxID(*input.TaxID)
		if err != nil {
			return err
		}
		taxID = value
	}

	name := c.Name
	if input.Name != nil {
		value, err := resolveIndividualName(*input.Name, details.FirstName, details.MiddleName, details.LastName)
		if err != nil {
			return err
		}
		name = value
	}

	changed := name != c.Name ||
		email != c.Email ||
		taxID != c.TaxID ||
		c.Individual == nil ||
		details.FirstName != c.Individual.FirstName ||
		details.LastName != c.Individual.LastName ||
		details.MiddleName != c.Individual.MiddleName ||
		!details.BirthDate.Equal(c.Individual.BirthDate)
	if !changed {
		return nil
	}

	c.Name = name
	c.Email = email
	c.TaxID = taxID
	c.Individual = &details
	c.UpdatedAt = now.UTC()

	return nil
}

func (c *Customer) Transition(next State) error {
	nextState, err := c.State.Transition(next)
	if err != nil {
		return err
	}

	c.State = nextState
	return nil
}

func NormalizeName(raw string) (string, error) {
	normalized, err := platformname.Normalize(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidName, err)
	}

	return normalized, nil
}

func NormalizeOptionalName(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}

	return NormalizeName(raw)
}

func NormalizeOptionalEmail(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}

	normalized, err := platformemail.Normalize(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidEmail, err)
	}

	return normalized, nil
}

func NormalizeTaxID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", nil
	}
	if !utf8.ValidString(id) {
		return "", fmt.Errorf("%w: must be valid UTF-8", ErrInvalidTaxID)
	}
	if len(id) > MaxTaxIDLength {
		return "", fmt.Errorf("%w: must be at most %d bytes", ErrInvalidTaxID, MaxTaxIDLength)
	}
	for _, r := range id {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: must not contain control characters", ErrInvalidTaxID)
		}
	}

	return id, nil
}

func NormalizeRegistrationNumber(raw string) (string, error) {
	return NormalizeTaxID(raw)
}

func NormalizeCountryCode(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" {
		return "", nil
	}
	if len(code) != MaxCountryCodeLength {
		return "", fmt.Errorf("%w: must be exactly %d letters", ErrInvalidCountryCode, MaxCountryCodeLength)
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return "", fmt.Errorf("%w: must contain only letters", ErrInvalidCountryCode)
		}
	}

	return code, nil
}

func NormalizeCurrencyCode(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalidCurrencyCode)
	}
	if len(code) != MaxCurrencyCodeLength {
		return "", fmt.Errorf("%w: must be exactly %d letters", ErrInvalidCurrencyCode, MaxCurrencyCodeLength)
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return "", fmt.Errorf("%w: must contain only letters", ErrInvalidCurrencyCode)
		}
	}

	return code, nil
}

func resolveCompanyName(raw, legalName, legalNameShort string) (string, error) {
	if raw != "" {
		return NormalizeName(raw)
	}
	if legalNameShort != "" {
		return legalNameShort, nil
	}

	return legalName, nil
}

func resolveIndividualName(raw, firstName, middleName, lastName string) (string, error) {
	if raw != "" {
		return NormalizeName(raw)
	}

	parts := make([]string, 0, 3)
	for _, part := range []string{firstName, middleName, lastName} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	return NormalizeName(strings.Join(parts, " "))
}
