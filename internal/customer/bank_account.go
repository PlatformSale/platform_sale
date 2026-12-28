package customer

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	MaxBankNameLength             = 255
	MaxBankIdentifierLength       = 32
	MaxAccountNumberLength        = 64
	MaxIBANLength                 = 34
	MaxCorrespondentAccountLength = 64
	MaxLabelLength                = 100
)

type BankAccount struct {
	ID                   uuid.UUID
	CustomerID           uuid.UUID
	Label                string
	BankName             string
	BankIdentifier       string
	AccountNumber        string
	IBAN                 string
	CorrespondentAccount string
	CurrencyCode         string
	State                BankAccountState
	ValidFrom            time.Time
	ValidTo              time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type CreateBankAccountInput struct {
	Label                string
	BankName             string
	BankIdentifier       string
	AccountNumber        string
	IBAN                 string
	CorrespondentAccount string
	CurrencyCode         string
}

func NewBankAccount(customerID uuid.UUID, input CreateBankAccountInput, now time.Time) (*BankAccount, error) {
	if customerID == uuid.Nil {
		return nil, fmt.Errorf("%w: customer must not be empty", ErrInvalidBankAccount)
	}

	label, err := normalizeOptionalText(input.Label, MaxLabelLength, ErrInvalidBankAccount)
	if err != nil {
		return nil, err
	}

	bankName, err := normalizeRequiredText(input.BankName, MaxBankNameLength, ErrInvalidBankAccount)
	if err != nil {
		return nil, err
	}

	bankIdentifier, err := normalizeOptionalText(input.BankIdentifier, MaxBankIdentifierLength, ErrInvalidBankAccount)
	if err != nil {
		return nil, err
	}

	accountNumber, err := normalizeRequiredText(input.AccountNumber, MaxAccountNumberLength, ErrInvalidBankAccount)
	if err != nil {
		return nil, err
	}

	iban, err := normalizeOptionalText(strings.ToUpper(strings.Join(strings.Fields(input.IBAN), "")), MaxIBANLength, ErrInvalidBankAccount)
	if err != nil {
		return nil, err
	}

	correspondentAccount, err := normalizeOptionalText(input.CorrespondentAccount, MaxCorrespondentAccountLength, ErrInvalidBankAccount)
	if err != nil {
		return nil, err
	}

	currencyCode, err := NormalizeCurrencyCode(input.CurrencyCode)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidBankAccount, err)
	}

	now = now.UTC()

	return &BankAccount{
		CustomerID:           customerID,
		Label:                label,
		BankName:             bankName,
		BankIdentifier:       bankIdentifier,
		AccountNumber:        accountNumber,
		IBAN:                 iban,
		CorrespondentAccount: correspondentAccount,
		CurrencyCode:         currencyCode,
		State:                BankAccountStateActive,
		ValidFrom:            now,
		CreatedAt:            now,
		UpdatedAt:            now,
	}, nil
}

func (a *BankAccount) Close(now time.Time) error {
	nextState, err := a.State.Transition(BankAccountStateClosed)
	if err != nil {
		return err
	}

	now = now.UTC()

	a.State = nextState
	a.ValidTo = now
	a.UpdatedAt = now
	return nil
}

func normalizeRequiredText(raw string, maxLength int, wrap error) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("%w: must not be empty", wrap)
	}
	if !utf8.ValidString(value) {
		return "", fmt.Errorf("%w: must be valid UTF-8", wrap)
	}
	if len(value) > maxLength {
		return "", fmt.Errorf("%w: must be at most %d bytes", wrap, maxLength)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: must not contain control characters", wrap)
		}
	}

	return value, nil
}

func normalizeOptionalText(raw string, maxLength int, wrap error) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}

	return normalizeRequiredText(raw, maxLength, wrap)
}
