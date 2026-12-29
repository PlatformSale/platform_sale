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

type UpdateBankAccountInput struct {
	Label                *string
	BankName             *string
	BankIdentifier       *string
	AccountNumber        *string
	IBAN                 *string
	CorrespondentAccount *string
	CurrencyCode         *string
	ExpectedUpdatedAt    *time.Time
}

func NewBankAccount(customerID uuid.UUID, input CreateBankAccountInput, now time.Time) (*BankAccount, error) {
	if customerID == uuid.Nil {
		return nil, fmt.Errorf("%w: customer must not be empty", ErrInvalidBankAccount)
	}

	label, err := normalizeBankAccountLabel(input.Label)
	if err != nil {
		return nil, err
	}

	bankName, err := normalizeBankAccountBankName(input.BankName)
	if err != nil {
		return nil, err
	}

	bankIdentifier, err := normalizeBankAccountBankIdentifier(input.BankIdentifier)
	if err != nil {
		return nil, err
	}

	accountNumber, err := normalizeBankAccountNumber(input.AccountNumber)
	if err != nil {
		return nil, err
	}

	iban, err := normalizeBankAccountIBAN(input.IBAN)
	if err != nil {
		return nil, err
	}

	correspondentAccount, err := normalizeBankAccountCorrespondentAccount(input.CorrespondentAccount)
	if err != nil {
		return nil, err
	}

	currencyCode, err := normalizeBankAccountCurrencyCode(input.CurrencyCode)
	if err != nil {
		return nil, err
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

func (a *BankAccount) ApplyUpdate(input UpdateBankAccountInput, now time.Time) error {
	if a.State != BankAccountStateActive {
		return fmt.Errorf("%w: bank account is %s", ErrInvalidBankAccountState, a.State)
	}

	label := a.Label
	if input.Label != nil {
		value, err := normalizeBankAccountLabel(*input.Label)
		if err != nil {
			return err
		}
		label = value
	}

	bankName := a.BankName
	if input.BankName != nil {
		value, err := normalizeBankAccountBankName(*input.BankName)
		if err != nil {
			return err
		}
		bankName = value
	}

	bankIdentifier := a.BankIdentifier
	if input.BankIdentifier != nil {
		value, err := normalizeBankAccountBankIdentifier(*input.BankIdentifier)
		if err != nil {
			return err
		}
		bankIdentifier = value
	}

	accountNumber := a.AccountNumber
	if input.AccountNumber != nil {
		value, err := normalizeBankAccountNumber(*input.AccountNumber)
		if err != nil {
			return err
		}
		accountNumber = value
	}

	iban := a.IBAN
	if input.IBAN != nil {
		value, err := normalizeBankAccountIBAN(*input.IBAN)
		if err != nil {
			return err
		}
		iban = value
	}

	correspondentAccount := a.CorrespondentAccount
	if input.CorrespondentAccount != nil {
		value, err := normalizeBankAccountCorrespondentAccount(*input.CorrespondentAccount)
		if err != nil {
			return err
		}
		correspondentAccount = value
	}

	currencyCode := a.CurrencyCode
	if input.CurrencyCode != nil {
		value, err := normalizeBankAccountCurrencyCode(*input.CurrencyCode)
		if err != nil {
			return err
		}
		currencyCode = value
	}

	changed := label != a.Label ||
		bankName != a.BankName ||
		bankIdentifier != a.BankIdentifier ||
		accountNumber != a.AccountNumber ||
		iban != a.IBAN ||
		correspondentAccount != a.CorrespondentAccount ||
		currencyCode != a.CurrencyCode
	if !changed {
		return nil
	}

	a.Label = label
	a.BankName = bankName
	a.BankIdentifier = bankIdentifier
	a.AccountNumber = accountNumber
	a.IBAN = iban
	a.CorrespondentAccount = correspondentAccount
	a.CurrencyCode = currencyCode
	a.UpdatedAt = now.UTC()

	return nil
}

func normalizeBankAccountLabel(raw string) (string, error) {
	return normalizeOptionalText(raw, MaxLabelLength, ErrInvalidBankAccount)
}

func normalizeBankAccountBankName(raw string) (string, error) {
	return normalizeRequiredText(raw, MaxBankNameLength, ErrInvalidBankAccount)
}

func normalizeBankAccountBankIdentifier(raw string) (string, error) {
	return normalizeOptionalText(raw, MaxBankIdentifierLength, ErrInvalidBankAccount)
}

func normalizeBankAccountNumber(raw string) (string, error) {
	return normalizeRequiredText(raw, MaxAccountNumberLength, ErrInvalidBankAccount)
}

func normalizeBankAccountIBAN(raw string) (string, error) {
	return normalizeOptionalText(strings.ToUpper(strings.Join(strings.Fields(raw), "")), MaxIBANLength, ErrInvalidBankAccount)
}

func normalizeBankAccountCorrespondentAccount(raw string) (string, error) {
	return normalizeOptionalText(raw, MaxCorrespondentAccountLength, ErrInvalidBankAccount)
}

func normalizeBankAccountCurrencyCode(raw string) (string, error) {
	code, err := NormalizeCurrencyCode(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidBankAccount, err)
	}

	return code, nil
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
