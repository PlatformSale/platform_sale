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

func NewCompanyCustomer(input CreateCompanyInput, now time.Time) (*Customer, error) {
	if input.CompanyID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidCompanyID)
	}
	if input.BusinessLineID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidBusinessLineID)
	}

	legalName, err := NormalizeName(input.LegalName)
	if err != nil {
		return nil, err
	}

	legalNameShort, err := NormalizeOptionalName(input.LegalNameShort)
	if err != nil {
		return nil, err
	}

	name, err := resolveCompanyName(input.Name, legalName, legalNameShort)
	if err != nil {
		return nil, err
	}

	email, err := NormalizeOptionalEmail(input.Email)
	if err != nil {
		return nil, err
	}

	taxID, err := NormalizeTaxID(input.TaxID)
	if err != nil {
		return nil, err
	}

	countryCode, err := NormalizeCountryCode(input.CountryCode)
	if err != nil {
		return nil, err
	}

	registrationNumber, err := NormalizeRegistrationNumber(input.RegistrationNumber)
	if err != nil {
		return nil, err
	}

	now = now.UTC()

	return &Customer{
		CompanyID:      input.CompanyID,
		BusinessLineID: input.BusinessLineID,
		Kind:           KindCompany,
		Name:           name,
		Email:          email,
		TaxID:          taxID,
		State:          StateActive,
		CreatedAt:      now,
		UpdatedAt:      now,
		Company: &CompanyDetails{
			LegalName:          legalName,
			LegalNameShort:     legalNameShort,
			RegistrationNumber: registrationNumber,
			CountryCode:        countryCode,
		},
	}, nil
}

func NewIndividualCustomer(input CreateIndividualInput, now time.Time) (*Customer, error) {
	if input.CompanyID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidCompanyID)
	}
	if input.BusinessLineID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidBusinessLineID)
	}

	firstName, err := NormalizeName(input.FirstName)
	if err != nil {
		return nil, err
	}

	lastName, err := NormalizeName(input.LastName)
	if err != nil {
		return nil, err
	}

	middleName, err := NormalizeOptionalName(input.MiddleName)
	if err != nil {
		return nil, err
	}

	name, err := resolveIndividualName(input.Name, firstName, middleName, lastName)
	if err != nil {
		return nil, err
	}

	email, err := NormalizeOptionalEmail(input.Email)
	if err != nil {
		return nil, err
	}

	taxID, err := NormalizeTaxID(input.TaxID)
	if err != nil {
		return nil, err
	}

	now = now.UTC()

	return &Customer{
		CompanyID:      input.CompanyID,
		BusinessLineID: input.BusinessLineID,
		Kind:           KindIndividual,
		Name:           name,
		Email:          email,
		TaxID:          taxID,
		State:          StateActive,
		CreatedAt:      now,
		UpdatedAt:      now,
		Individual: &IndividualDetails{
			FirstName:  firstName,
			LastName:   lastName,
			MiddleName: middleName,
			BirthDate:  input.BirthDate,
		},
	}, nil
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
