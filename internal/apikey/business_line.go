package apikey

import (
	"errors"

	"github.com/google/uuid"
)

var ErrBusinessLineMismatch = errors.New("api key business line mismatch")

// ResolveEffectiveBusinessLine returns the business line the request must work within.
// A nil key or a key without a business line imposes no restriction and returns requested as is.
// Otherwise requested == nil resolves to the key's business line, and a different requested
// business line results in ErrBusinessLineMismatch.
func ResolveEffectiveBusinessLine(key *Key, requested *uuid.UUID) (*uuid.UUID, error) {
	if key == nil || key.BusinessLineID == nil {
		return requested, nil
	}
	if requested == nil {
		keyLine := *key.BusinessLineID
		return &keyLine, nil
	}
	if *requested != *key.BusinessLineID {
		return nil, ErrBusinessLineMismatch
	}

	result := *requested
	return &result, nil
}
