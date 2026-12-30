package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/apikey"
	"github.com/PlatformSale/platform_sale/internal/audit"
)

type APIKeyService interface {
	List(ctx context.Context, companyID uuid.UUID) ([]apikey.Key, error)
	Create(ctx context.Context, actor audit.Actor, companyID uuid.UUID, input apikey.CreateInput) (*apikey.CreateResult, error)
	Revoke(ctx context.Context, actor audit.Actor, companyID, id uuid.UUID) (*apikey.Key, error)
}

type APIKeyHandler struct {
	service APIKeyService
	now     func() time.Time
}

func NewAPIKeyHandler(service APIKeyService) (*APIKeyHandler, error) {
	if service == nil {
		return nil, errors.New("api key service is required")
	}

	return &APIKeyHandler{
		service: service,
		now:     time.Now,
	}, nil
}

func (h *APIKeyHandler) RegisterRoutes(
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

	group := api.Group("/api-keys", sessionMiddleware.Require(), csrfMiddleware.Require())
	group.GET("", h.list)
	group.POST("", h.create)
	group.POST("/:id/revoke", h.revoke)

	return nil
}

type apiKeyResponse struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	KeyID           string   `json:"key_id"`
	KeyPrefix       string   `json:"key_prefix"`
	Scopes          []string `json:"scopes"`
	State           string   `json:"state"`
	CreatedByUserID string   `json:"created_by_user_id"`
	CreatedAt       string   `json:"created_at"`
	ExpiresAt       *string  `json:"expires_at"`
	RevokedAt       *string  `json:"revoked_at"`
	LastUsedAt      *string  `json:"last_used_at"`
	BusinessLineID  *string  `json:"business_line_id"`
}

type createAPIKeyRequest struct {
	Name           string   `json:"name"`
	Scopes         []string `json:"scopes"`
	ExpiresAt      *string  `json:"expires_at"`
	BusinessLineID *string  `json:"business_line_id"`
}

func (h *APIKeyHandler) toResponse(key *apikey.Key) apiKeyResponse {
	scopes := key.Scopes
	if scopes == nil {
		scopes = []string{}
	}

	return apiKeyResponse{
		ID:              key.ID.String(),
		Name:            key.Name,
		KeyID:           key.KeyID,
		KeyPrefix:       key.KeyPrefix(),
		Scopes:          scopes,
		State:           string(key.State(h.now())),
		CreatedByUserID: key.CreatedByUserID.String(),
		CreatedAt:       formatRFC3339UTC(key.CreatedAt),
		ExpiresAt:       formatOptionalTimePtr(key.ExpiresAt),
		RevokedAt:       formatOptionalTimePtr(key.RevokedAt),
		LastUsedAt:      formatOptionalTimePtr(key.LastUsedAt),
		BusinessLineID:  apikey.OptionalUUIDString(key.BusinessLineID),
	}
}

func (h *APIKeyHandler) list(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "list api keys")
	if !ok {
		return
	}

	keys, err := h.service.List(c.Request.Context(), tenant.ID)
	if err != nil {
		writeAPIKeyError(c, err)
		return
	}

	response := make([]apiKeyResponse, 0, len(keys))
	for i := range keys {
		response = append(response, h.toResponse(&keys[i]))
	}

	c.JSON(http.StatusOK, gin.H{
		"api_keys":         response,
		"available_scopes": apikey.AvailableScopes(),
	})
}

func (h *APIKeyHandler) create(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "create api key")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "create api key")
	if !ok {
		return
	}

	var req createAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		raw := strings.TrimSpace(*req.ExpiresAt)
		if raw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil || parsed.IsZero() {
				abortJSON(c, http.StatusBadRequest, "invalid_request")
				return
			}
			parsed = parsed.UTC()
			expiresAt = &parsed
		}
	}

	var businessLineID *uuid.UUID
	if req.BusinessLineID != nil {
		raw := strings.TrimSpace(*req.BusinessLineID)
		if raw != "" {
			parsed, ok := parseRequiredUUID(raw)
			if !ok {
				abortJSON(c, http.StatusBadRequest, "invalid_request")
				return
			}
			businessLineID = &parsed
		}
	}

	created, err := h.service.Create(c.Request.Context(), actor, tenant.ID, apikey.CreateInput{
		Name:           req.Name,
		Scopes:         req.Scopes,
		ExpiresAt:      expiresAt,
		BusinessLineID: businessLineID,
	})
	if err != nil {
		writeAPIKeyError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"api_key": h.toResponse(created.Key),
		"secret":  created.Secret,
	})
}

func (h *APIKeyHandler) revoke(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "revoke api key")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "revoke api key")
	if !ok {
		return
	}

	id, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	revoked, err := h.service.Revoke(c.Request.Context(), actor, tenant.ID, id)
	if err != nil {
		writeAPIKeyError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"api_key": h.toResponse(revoked)})
}

func writeAPIKeyError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, apikey.ErrNotFound):
		abortJSON(c, http.StatusNotFound, "not_found")
	case errors.Is(err, apikey.ErrInvalidName):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_name")
	case errors.Is(err, apikey.ErrInvalidScopes):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_scopes")
	case errors.Is(err, apikey.ErrInvalidExpiry):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_expires_at")
	case errors.Is(err, apikey.ErrInvalidBusinessLineID):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_business_line_id")
	default:
		slog.Error("api key request failed", "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
	}
}

func formatOptionalTimePtr(value *time.Time) *string {
	if value == nil || value.IsZero() {
		return nil
	}

	formatted := formatRFC3339UTC(*value)
	return &formatted
}
