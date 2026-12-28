package company

import "fmt"

type BusinessLineState string

const (
	BusinessLineStateActive   BusinessLineState = "active"
	BusinessLineStateArchived BusinessLineState = "archived"
)

var businessLineStateTransitions = map[BusinessLineState][]BusinessLineState{
	BusinessLineStateActive:   {BusinessLineStateArchived},
	BusinessLineStateArchived: {BusinessLineStateActive},
}

func (s BusinessLineState) IsValid() bool {
	_, ok := businessLineStateTransitions[s]
	return ok
}

func (s BusinessLineState) CanTransitionTo(next BusinessLineState) bool {
	for _, allowed := range businessLineStateTransitions[s] {
		if allowed == next {
			return true
		}
	}

	return false
}

func (s BusinessLineState) Transition(next BusinessLineState) (BusinessLineState, error) {
	if !s.IsValid() {
		return "", fmt.Errorf("%w: %q", ErrInvalidBusinessLineState, s)
	}
	if !next.IsValid() {
		return "", fmt.Errorf("%w: %q", ErrInvalidBusinessLineState, next)
	}
	if !s.CanTransitionTo(next) {
		return "", fmt.Errorf("%w: %s -> %s", ErrInvalidBusinessLineTransition, s, next)
	}

	return next, nil
}
