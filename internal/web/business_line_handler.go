package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/company"
)

type BusinessLineLister interface {
	ListBusinessLines(ctx context.Context, companyID uuid.UUID) ([]company.BusinessLine, error)
}

type BusinessLineHandler struct {
	lister BusinessLineLister
}

func NewBusinessLineHandler(lister BusinessLineLister) (*BusinessLineHandler, error) {
	if lister == nil {
		return nil, errors.New("business line lister is required")
	}

	return &BusinessLineHandler{lister: lister}, nil
}

func (h *BusinessLineHandler) RegisterRoutes(api *gin.RouterGroup, sessionMiddleware *SessionMiddleware) error {
	if api == nil {
		return errors.New("api router group is required")
	}
	if sessionMiddleware == nil {
		return errors.New("session middleware is required")
	}

	group := api.Group("/business-lines", sessionMiddleware.Require())
	group.GET("", h.list)

	return nil
}

type businessLineResponse struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
}

func (h *BusinessLineHandler) list(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "list business lines")
	if !ok {
		return
	}

	lines, err := h.lister.ListBusinessLines(c.Request.Context(), tenant.ID)
	if err != nil {
		slog.Error("list business lines", "company_id", tenant.ID, "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return
	}

	response := make([]businessLineResponse, 0, len(lines))
	for _, line := range lines {
		response = append(response, businessLineResponse{
			ID:    line.ID.String(),
			Name:  line.Name,
			State: string(line.State),
		})
	}

	c.JSON(http.StatusOK, gin.H{"business_lines": response})
}

func tenantOrInternalError(c *gin.Context, action string) (*company.Company, bool) {
	tenant, ok := TenantFromContext(c)
	if !ok {
		slog.Error(action, "error", "tenant is missing from context")
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return nil, false
	}

	return tenant, true
}
