package registration

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/user"
)

func newAuditEntry(
	companyID uuid.UUID,
	actor audit.Actor,
	rootEntityType string,
	rootEntityID uuid.UUID,
	entityType string,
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
		RootEntityType: rootEntityType,
		RootEntityID:   rootEntityID,
		EntityType:     entityType,
		EntityID:       entityID,
		Action:         action,
		Changes:        audit.NormalizeChanges(raw),
		CreatedAt:      createdAt,
	}, nil
}

func newCompanyCreatedEntry(c *company.Company, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	return newAuditEntry(
		c.ID,
		actor,
		audit.EntityTypeCompany,
		c.ID,
		audit.EntityTypeCompany,
		c.ID,
		audit.ActionCompanyCreated,
		map[string][2]any{
			"name":   [2]any{nil, c.Name},
			"domain": [2]any{nil, c.Domain},
			"state":  [2]any{nil, string(c.State)},
		},
		createdAt,
	)
}

func newUserCreatedEntry(u *user.User, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	return newAuditEntry(
		u.CompanyID,
		actor,
		audit.EntityTypeCompany,
		u.CompanyID,
		audit.EntityTypeUser,
		u.ID,
		audit.ActionUserCreated,
		map[string][2]any{
			"email": [2]any{nil, u.Email},
			"state": [2]any{nil, string(u.State)},
		},
		createdAt,
	)
}

func newBusinessLineCreatedEntry(l *company.BusinessLine, actor audit.Actor, createdAt time.Time) (*audit.Entry, error) {
	return newAuditEntry(
		l.CompanyID,
		actor,
		audit.EntityTypeCompany,
		l.CompanyID,
		audit.EntityTypeBusinessLine,
		l.ID,
		audit.ActionBusinessLineCreated,
		map[string][2]any{
			"name":  [2]any{nil, l.Name},
			"state": [2]any{nil, string(l.State)},
		},
		createdAt,
	)
}

func newCompanyStateChangedEntry(
	companyID uuid.UUID,
	from, to company.State,
	actor audit.Actor,
	createdAt time.Time,
) (*audit.Entry, error) {
	return newAuditEntry(
		companyID,
		actor,
		audit.EntityTypeCompany,
		companyID,
		audit.EntityTypeCompany,
		companyID,
		audit.ActionCompanyStateChanged,
		map[string][2]any{
			"state": [2]any{string(from), string(to)},
		},
		createdAt,
	)
}

func newUserStateChangedEntry(
	companyID, userID uuid.UUID,
	from, to user.State,
	actor audit.Actor,
	createdAt time.Time,
) (*audit.Entry, error) {
	return newAuditEntry(
		companyID,
		actor,
		audit.EntityTypeCompany,
		companyID,
		audit.EntityTypeUser,
		userID,
		audit.ActionUserStateChanged,
		map[string][2]any{
			"state": [2]any{string(from), string(to)},
		},
		createdAt,
	)
}
