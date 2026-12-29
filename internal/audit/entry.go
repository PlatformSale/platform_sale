package audit

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	EntityTypeCompany      = "company"
	EntityTypeUser         = "user"
	EntityTypeBusinessLine = "business_line"
	EntityTypeCustomer     = "customer"
	EntityTypeBankAccount  = "bank_account"
	EntityTypeAPIKey       = "api_key"
)

const (
	ActionCompanyCreated           = "company.created"
	ActionCompanyStateChanged      = "company.state_changed"
	ActionUserCreated              = "user.created"
	ActionUserStateChanged         = "user.state_changed"
	ActionBusinessLineCreated      = "business_line.created"
	ActionBusinessLineUpdated      = "business_line.updated"
	ActionBusinessLineStateChanged = "business_line.state_changed"
	ActionCustomerCreated          = "customer.created"
	ActionCustomerUpdated          = "customer.updated"
	ActionCustomerArchived         = "customer.archived"
	ActionCustomerStateChanged     = "customer.state_changed"
	ActionBankAccountCreated       = "bank_account.created"
	ActionBankAccountUpdated       = "bank_account.updated"
	ActionBankAccountClosed        = "bank_account.closed"
	ActionAPIKeyCreated            = "api_key.created"
	ActionAPIKeyRevoked            = "api_key.revoked"
)

type Changes json.RawMessage

func (c Changes) MarshalJSON() ([]byte, error) {
	if len(c) == 0 {
		return []byte("{}"), nil
	}
	if !json.Valid(c) {
		return nil, fmt.Errorf("invalid audit changes json")
	}

	return []byte(c), nil
}

func (c *Changes) UnmarshalJSON(data []byte) error {
	if len(data) == 0 {
		*c = Changes("{}")
		return nil
	}

	*c = Changes(append([]byte(nil), data...))
	return nil
}

type Entry struct {
	ID             uuid.UUID
	CompanyID      uuid.UUID
	Actor          Actor
	RootEntityType string
	RootEntityID   uuid.UUID
	EntityType     string
	EntityID       uuid.UUID
	Action         string
	Changes        Changes
	CreatedAt      time.Time
}

func (e Entry) Validate() error {
	if e.CompanyID == uuid.Nil {
		return fmt.Errorf("%w: company id is required", ErrInvalidEntry)
	}
	if err := e.Actor.Validate(); err != nil {
		return err
	}
	if e.RootEntityType == "" {
		return fmt.Errorf("%w: root entity type is required", ErrInvalidEntry)
	}
	if e.RootEntityID == uuid.Nil {
		return fmt.Errorf("%w: root entity id is required", ErrInvalidEntry)
	}
	if e.EntityType == "" {
		return fmt.Errorf("%w: entity type is required", ErrInvalidEntry)
	}
	if e.EntityID == uuid.Nil {
		return fmt.Errorf("%w: entity id is required", ErrInvalidEntry)
	}
	if e.Action == "" {
		return fmt.Errorf("%w: action is required", ErrInvalidEntry)
	}
	if e.CreatedAt.IsZero() {
		return fmt.Errorf("%w: created at is required", ErrInvalidEntry)
	}
	if len(e.Changes) > 0 {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(e.Changes, &object); err != nil || object == nil {
			return fmt.Errorf("%w: changes must be a json object", ErrInvalidEntry)
		}
	}

	return nil
}

type EntityRef struct {
	Type string
	ID   uuid.UUID
}

func (r EntityRef) Validate() error {
	if r.Type == "" {
		return fmt.Errorf("%w: entity type is required", ErrInvalidFilter)
	}
	if r.ID == uuid.Nil {
		return fmt.Errorf("%w: entity id is required", ErrInvalidFilter)
	}

	return nil
}

type Filter struct {
	Root   *EntityRef
	Entity *EntityRef
}

func (f Filter) Validate() error {
	if f.Root != nil {
		if err := f.Root.Validate(); err != nil {
			return err
		}
	}
	if f.Entity != nil {
		if err := f.Entity.Validate(); err != nil {
			return err
		}
	}

	return nil
}

func NormalizeChanges(raw []byte) Changes {
	if len(raw) == 0 {
		return Changes("{}")
	}

	return Changes(append([]byte(nil), raw...))
}
