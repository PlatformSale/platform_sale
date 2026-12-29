package customer

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/audit"
)

func newAuditEntry(
	companyID uuid.UUID,
	actor audit.Actor,
	entityID uuid.UUID,
	action string,
	changes map[string][2]any,
	createdAt time.Time,
) (*audit.Entry, error) {
	raw, err := json.Marshal(changes)
	if err != nil {
		return nil, fmt.Errorf("marshal audit changes: %w", err)
	}

	return &audit.Entry{
		CompanyID:      companyID,
		Actor:          actor,
		RootEntityType: audit.EntityTypeCompany,
		RootEntityID:   companyID,
		EntityType:     audit.EntityTypeCustomer,
		EntityID:       entityID,
		Action:         action,
		Changes:        audit.NormalizeChanges(raw),
		CreatedAt:      createdAt,
	}, nil
}

func newBankAccountAuditEntry(
	companyID, customerID, bankAccountID uuid.UUID,
	actor audit.Actor,
	action string,
	changes map[string][2]any,
	createdAt time.Time,
) (*audit.Entry, error) {
	raw, err := json.Marshal(changes)
	if err != nil {
		return nil, fmt.Errorf("marshal audit changes: %w", err)
	}

	return &audit.Entry{
		CompanyID:      companyID,
		Actor:          actor,
		RootEntityType: audit.EntityTypeCustomer,
		RootEntityID:   customerID,
		EntityType:     audit.EntityTypeBankAccount,
		EntityID:       bankAccountID,
		Action:         action,
		Changes:        audit.NormalizeChanges(raw),
		CreatedAt:      createdAt,
	}, nil
}

type bankAccountAuditField struct {
	name   string
	always bool
	value  func(*BankAccount) string
}

var bankAccountAuditFields = []bankAccountAuditField{
	{name: "label", value: func(a *BankAccount) string { return a.Label }},
	{name: "bank_name", always: true, value: func(a *BankAccount) string { return a.BankName }},
	{name: "bank_identifier", value: func(a *BankAccount) string { return a.BankIdentifier }},
	{name: "account_number", always: true, value: func(a *BankAccount) string { return a.AccountNumber }},
	{name: "iban", value: func(a *BankAccount) string { return a.IBAN }},
	{name: "correspondent_account", value: func(a *BankAccount) string { return a.CorrespondentAccount }},
	{name: "currency_code", always: true, value: func(a *BankAccount) string { return a.CurrencyCode }},
}

func newBankAccountCreatedEntry(companyID uuid.UUID, a *BankAccount, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	changes := map[string][2]any{
		"state": [2]any{nil, string(a.State)},
	}
	for _, field := range bankAccountAuditFields {
		value := bankAccountAuditFieldValue(a, field)
		if field.always || value != "" {
			changes[field.name] = [2]any{nil, value}
		}
	}

	return newBankAccountAuditEntry(
		companyID,
		a.CustomerID,
		a.ID,
		actor,
		audit.ActionBankAccountCreated,
		changes,
		createdAt,
	)
}

func newBankAccountUpdatedEntry(companyID uuid.UUID, before, after *BankAccount, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	changes := diffBankAccount(before, after)
	if len(changes) == 0 {
		return nil, nil
	}

	return newBankAccountAuditEntry(
		companyID,
		after.CustomerID,
		after.ID,
		actor,
		audit.ActionBankAccountUpdated,
		changes,
		createdAt,
	)
}

func newBankAccountClosedEntry(companyID uuid.UUID, before, after *BankAccount, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	changes := map[string][2]any{
		"state": [2]any{string(before.State), string(after.State)},
	}
	if before.ValidTo.IsZero() {
		changes["valid_to"] = [2]any{nil, after.ValidTo.UTC().Format(time.RFC3339Nano)}
	} else {
		changes["valid_to"] = [2]any{
			before.ValidTo.UTC().Format(time.RFC3339Nano),
			after.ValidTo.UTC().Format(time.RFC3339Nano),
		}
	}

	return newBankAccountAuditEntry(
		companyID,
		after.CustomerID,
		after.ID,
		actor,
		audit.ActionBankAccountClosed,
		changes,
		createdAt,
	)
}

func diffBankAccount(before, after *BankAccount) map[string][2]any {
	changes := make(map[string][2]any)

	for _, field := range bankAccountAuditFields {
		oldValue := bankAccountAuditFieldValue(before, field)
		newValue := bankAccountAuditFieldValue(after, field)
		if oldValue != newValue {
			changes[field.name] = [2]any{oldValue, newValue}
		}
	}

	return changes
}

func bankAccountAuditFieldValue(a *BankAccount, field bankAccountAuditField) string {
	if a == nil {
		return ""
	}

	return field.value(a)
}

func newCustomerCreatedEntry(c *Customer, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	changes := map[string][2]any{
		"kind":             [2]any{nil, string(c.Kind)},
		"name":             [2]any{nil, c.Name},
		"business_line_id": [2]any{nil, c.BusinessLineID.String()},
		"state":            [2]any{nil, string(c.State)},
	}
	if c.Email != "" {
		changes["email"] = [2]any{nil, c.Email}
	}
	if c.TaxID != "" {
		changes["tax_id"] = [2]any{nil, c.TaxID}
	}
	for field, pair := range customerDetailsChanges(nil, c) {
		changes[field] = pair
	}

	return newAuditEntry(c.CompanyID, actor, c.ID, audit.ActionCustomerCreated, changes, createdAt)
}

func newCustomerUpdatedEntry(before, after *Customer, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	changes := diffCustomer(before, after)
	if len(changes) == 0 {
		return nil, nil
	}

	return newAuditEntry(
		after.CompanyID,
		actor,
		after.ID,
		audit.ActionCustomerUpdated,
		changes,
		createdAt,
	)
}

func newCustomerArchivedEntry(companyID, customerID uuid.UUID, from, to State, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	return newAuditEntry(
		companyID,
		actor,
		customerID,
		audit.ActionCustomerArchived,
		map[string][2]any{
			"state": [2]any{string(from), string(to)},
		},
		createdAt,
	)
}

func newCustomerStateChangedEntry(companyID, customerID uuid.UUID, from, to State, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	return newAuditEntry(
		companyID,
		actor,
		customerID,
		audit.ActionCustomerStateChanged,
		map[string][2]any{
			"state": [2]any{string(from), string(to)},
		},
		createdAt,
	)
}

func diffCustomer(before, after *Customer) map[string][2]any {
	changes := make(map[string][2]any)

	for _, field := range []string{"name", "email", "tax_id"} {
		oldValue := customerField(before, field)
		newValue := customerField(after, field)
		if oldValue != newValue {
			changes[field] = [2]any{oldValue, newValue}
		}
	}

	for field, pair := range customerDetailsChanges(before, after) {
		changes[field] = pair
	}

	return changes
}

func customerField(c *Customer, field string) string {
	if c == nil {
		return ""
	}

	switch field {
	case "name":
		return c.Name
	case "email":
		return c.Email
	case "tax_id":
		return c.TaxID
	default:
		return ""
	}
}

func customerDetailsChanges(before, after *Customer) map[string][2]any {
	changes := make(map[string][2]any)

	switch {
	case after != nil && after.Company != nil:
		fields := []string{"legal_name", "legal_name_short", "registration_number", "country_code"}
		for _, field := range fields {
			oldValue := companyField(before, field)
			newValue := companyField(after, field)
			if oldValue != newValue {
				changes[field] = [2]any{oldValue, newValue}
			}
		}
	case after != nil && after.Individual != nil:
		fields := []string{"first_name", "last_name", "middle_name"}
		for _, field := range fields {
			oldValue := individualField(before, field)
			newValue := individualField(after, field)
			if oldValue != newValue {
				changes[field] = [2]any{oldValue, newValue}
			}
		}
		if !reflect.DeepEqual(birthDate(before), birthDate(after)) {
			changes["birth_date"] = [2]any{birthDate(before), birthDate(after)}
		}
	}

	return changes
}

func companyField(c *Customer, field string) string {
	if c == nil || c.Company == nil {
		return ""
	}

	switch field {
	case "legal_name":
		return c.Company.LegalName
	case "legal_name_short":
		return c.Company.LegalNameShort
	case "registration_number":
		return c.Company.RegistrationNumber
	case "country_code":
		return c.Company.CountryCode
	default:
		return ""
	}
}

func individualField(c *Customer, field string) string {
	if c == nil || c.Individual == nil {
		return ""
	}

	switch field {
	case "first_name":
		return c.Individual.FirstName
	case "last_name":
		return c.Individual.LastName
	case "middle_name":
		return c.Individual.MiddleName
	default:
		return ""
	}
}

func birthDate(c *Customer) any {
	if c == nil || c.Individual == nil {
		return nil
	}
	if c.Individual.BirthDate.IsZero() {
		return nil
	}

	return c.Individual.BirthDate.UTC().Format("2006-01-02")
}
