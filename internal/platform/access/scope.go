package access

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

var ErrInvalidScope = errors.New("invalid access scope")

type Scope struct {
	CompanyID      uuid.UUID
	BusinessLineID *uuid.UUID
}

type AccessScope = Scope

func NewScope(companyID uuid.UUID, businessLineID *uuid.UUID) (Scope, error) {
	scope := Scope{CompanyID: companyID, BusinessLineID: businessLineID}
	if err := scope.Validate(); err != nil {
		return Scope{}, err
	}

	return scope, nil
}

func (s Scope) Validate() error {
	if s.CompanyID == uuid.Nil {
		return fmt.Errorf("%w: company id is required", ErrInvalidScope)
	}
	if s.BusinessLineID != nil && *s.BusinessLineID == uuid.Nil {
		return fmt.Errorf("%w: business line id must not be nil uuid", ErrInvalidScope)
	}

	return nil
}

func (s Scope) IsCompanyWide() bool {
	return s.BusinessLineID == nil
}
