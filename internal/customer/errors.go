package customer

import "errors"

var (
	ErrNotFound                     = errors.New("customer not found")
	ErrInvalidCompanyID             = errors.New("invalid company id")
	ErrInvalidBusinessLineID        = errors.New("invalid business line id")
	ErrInvalidKind                  = errors.New("invalid customer kind")
	ErrInvalidName                  = errors.New("invalid customer name")
	ErrInvalidEmail                 = errors.New("invalid customer email")
	ErrInvalidTaxID                 = errors.New("invalid customer tax id")
	ErrInvalidCountryCode           = errors.New("invalid country code")
	ErrInvalidCurrencyCode          = errors.New("invalid currency code")
	ErrInvalidState                 = errors.New("invalid customer state")
	ErrInvalidTransition            = errors.New("invalid customer state transition")
	ErrArchived                     = errors.New("customer is archived")
	ErrStateConflict                = errors.New("customer state changed concurrently")
	ErrUpdateConflict               = errors.New("customer changed concurrently")
	ErrEmailTaken                   = errors.New("customer email already taken")
	ErrTaxIDTaken                   = errors.New("customer tax id already taken")
	ErrInvalidPagination            = errors.New("invalid customer pagination")
	ErrInvalidBankAccount           = errors.New("invalid bank account")
	ErrInvalidBankAccountState      = errors.New("invalid bank account state")
	ErrInvalidBankAccountTransition = errors.New("invalid bank account state transition")
	ErrBankAccountNotFound          = errors.New("bank account not found")
	ErrBankAccountStateConflict     = errors.New("bank account state changed concurrently")
	ErrBankAccountUpdateConflict    = errors.New("bank account changed concurrently")
)
