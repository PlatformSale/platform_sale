package customer

import "fmt"

type BankAccountState string

const (
	BankAccountStateActive BankAccountState = "active"
	BankAccountStateClosed BankAccountState = "closed"
)

var bankAccountStateTransitions = map[BankAccountState][]BankAccountState{
	BankAccountStateActive: {BankAccountStateClosed},
	BankAccountStateClosed: {},
}

func (s BankAccountState) IsValid() bool {
	_, ok := bankAccountStateTransitions[s]
	return ok
}

func (s BankAccountState) CanTransitionTo(next BankAccountState) bool {
	for _, allowed := range bankAccountStateTransitions[s] {
		if allowed == next {
			return true
		}
	}

	return false
}

func (s BankAccountState) Transition(next BankAccountState) (BankAccountState, error) {
	if !s.IsValid() {
		return "", fmt.Errorf("%w: %q", ErrInvalidBankAccountState, s)
	}
	if !next.IsValid() {
		return "", fmt.Errorf("%w: %q", ErrInvalidBankAccountState, next)
	}
	if !s.CanTransitionTo(next) {
		return "", fmt.Errorf("%w: %s -> %s", ErrInvalidBankAccountTransition, s, next)
	}

	return next, nil
}
