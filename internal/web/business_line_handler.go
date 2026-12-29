package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
)

type BusinessLineService interface {
	ListBusinessLines(ctx context.Context, companyID uuid.UUID) ([]company.BusinessLine, error)
	CreateBusinessLine(ctx context.Context, actor audit.Actor, companyID uuid.UUID, name string) (*company.BusinessLine, error)
	UpdateBusinessLineName(ctx context.Context, actor audit.Actor, companyID, id uuid.UUID, name string, expectedUpdatedAt *time.Time) (*company.BusinessLine, error)
	TransitionBusinessLineState(ctx context.Context, actor audit.Actor, companyID, id uuid.UUID, next company.BusinessLineState) (*company.BusinessLine, error)
}

type BusinessLineHandler struct {
	service BusinessLineService
}

func NewBusinessLineHandler(service BusinessLineService) (*BusinessLineHandler, error) {
	if service == nil {
		return nil, errors.New("business line service is required")
	}

	return &BusinessLineHandler{service: service}, nil
}

func (h *BusinessLineHandler) RegisterRoutes(
	api *gin.RouterGroup,
	sessionMiddleware *SessionMiddleware,
	csrfMiddleware *CSRFMiddleware,
) error {
	if api == nil {
		return errors.New("api router group is required")
	}
	if sessionMiddleware == nil {
		return errors.New("session middleware is required")
	}
	if csrfMiddleware == nil {
		return errors.New("csrf middleware is required")
	}

	group := api.Group("/business-lines", sessionMiddleware.Require(), csrfMiddleware.Require())
	group.GET("", h.list)
	group.POST("", h.create)
	group.PATCH("/:id", h.update)
	group.PATCH("/:id/state", h.updateState)

	return nil
}

type businessLineResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	State     string `json:"state"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func toBusinessLineResponse(line company.BusinessLine) businessLineResponse {
	return businessLineResponse{
		ID:        line.ID.String(),
		Name:      line.Name,
		State:     string(line.State),
		CreatedAt: formatRFC3339UTC(line.CreatedAt),
		UpdatedAt: formatRFC3339UTC(line.UpdatedAt),
	}
}

type createBusinessLineRequest struct {
	Name string `json:"name"`
}

type updateBusinessLineRequest struct {
	Name              string  `json:"name"`
	ExpectedUpdatedAt *string `json:"expected_updated_at"`
}

type updateBusinessLineStateRequest struct {
	State string `json:"state"`
}

func (h *BusinessLineHandler) list(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "list business lines")
	if !ok {
		return
	}

	lines, err := h.service.ListBusinessLines(c.Request.Context(), tenant.ID)
	if err != nil {
		writeBusinessLineError(c, err)
		return
	}

	response := make([]businessLineResponse, 0, len(lines))
	for _, line := range lines {
		response = append(response, toBusinessLineResponse(line))
	}

	c.JSON(http.StatusOK, gin.H{"business_lines": response})
}

func (h *BusinessLineHandler) create(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "create business line")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "create business line")
	if !ok {
		return
	}

	var req createBusinessLineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	created, err := h.service.CreateBusinessLine(c.Request.Context(), actor, tenant.ID, req.Name)
	if err != nil {
		writeBusinessLineError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"business_line": toBusinessLineResponse(*created)})
}

func (h *BusinessLineHandler) update(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "update business line")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "update business line")
	if !ok {
		return
	}

	id, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var req updateBusinessLineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var expectedUpdatedAt *time.Time
	if req.ExpectedUpdatedAt != nil {
		parsed, err := time.Parse(time.RFC3339Nano, *req.ExpectedUpdatedAt)
		if err != nil || parsed.IsZero() {
			abortJSON(c, http.StatusBadRequest, "invalid_request")
			return
		}
		parsed = parsed.UTC()
		expectedUpdatedAt = &parsed
	}

	updated, err := h.service.UpdateBusinessLineName(c.Request.Context(), actor, tenant.ID, id, req.Name, expectedUpdatedAt)
	if err != nil {
		writeBusinessLineError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"business_line": toBusinessLineResponse(*updated)})
}

func (h *BusinessLineHandler) updateState(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "update business line state")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "update business line state")
	if !ok {
		return
	}

	id, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var req updateBusinessLineStateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	updated, err := h.service.TransitionBusinessLineState(
		c.Request.Context(),
		actor,
		tenant.ID,
		id,
		company.BusinessLineState(req.State),
	)
	if err != nil {
		writeBusinessLineError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"business_line": toBusinessLineResponse(*updated)})
}

func writeBusinessLineError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, company.ErrBusinessLineNotFound):
		abortJSON(c, http.StatusNotFound, "not_found")
	case errors.Is(err, company.ErrBusinessLineNameTaken):
		abortJSON(c, http.StatusConflict, "business_line_name_taken")
	case errors.Is(err, company.ErrBusinessLineUpdateConflict):
		abortJSON(c, http.StatusConflict, "conflict")
	case errors.Is(err, company.ErrBusinessLineStateConflict):
		abortJSON(c, http.StatusConflict, "state_conflict")
	case errors.Is(err, company.ErrLastActiveBusinessLine):
		abortJSON(c, http.StatusConflict, "last_active_business_line")
	case errors.Is(err, company.ErrInvalidBusinessLineName):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_name")
	case errors.Is(err, company.ErrInvalidBusinessLineState):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_state")
	case errors.Is(err, company.ErrInvalidBusinessLineTransition):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_transition")
	default:
		slog.Error("business line request failed", "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
	}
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
