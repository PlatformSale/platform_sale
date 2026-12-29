package customer

import (
	"context"

	"github.com/PlatformSale/platform_sale/internal/audit"
)

type AuditRecorder interface {
	Create(ctx context.Context, e *audit.Entry) (*audit.Entry, error)
}

type Repositories struct {
	Customers Repository
	Audit     AuditRecorder
}

type Transactor interface {
	WithinTx(ctx context.Context, fn func(repos Repositories) error) error
}
