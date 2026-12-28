package customer

import "fmt"

type State string

const (
	StateActive   State = "active"
	StateArchived State = "archived"
)

var stateTransitions = map[State][]State{
	StateActive:   {StateArchived},
	StateArchived: {StateActive},
}

func (s State) IsValid() bool {
	_, ok := stateTransitions[s]
	return ok
}

func (s State) CanTransitionTo(next State) bool {
	for _, allowed := range stateTransitions[s] {
		if allowed == next {
			return true
		}
	}

	return false
}

func (s State) Transition(next State) (State, error) {
	if !s.IsValid() {
		return "", fmt.Errorf("%w: %q", ErrInvalidState, s)
	}
	if !next.IsValid() {
		return "", fmt.Errorf("%w: %q", ErrInvalidState, next)
	}
	if !s.CanTransitionTo(next) {
		return "", fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, s, next)
	}

	return next, nil
}
