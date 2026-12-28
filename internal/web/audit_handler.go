package web

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/audit"
)

const (
	defaultAuditLimit = 20
	maxAuditLimit     = 100
)

type AuditService interface {
	List(ctx context.Context, companyID uuid.UUID, filter audit.Filter, limit, offset int) (audit.ListResult, error)
}

type AuditHandler struct {
	service AuditService
}

func NewAuditHandler(service AuditService) (*AuditHandler, error) {
	if service == nil {
		return nil, errors.New("audit service is required")
	}

	return &AuditHandler{service: service}, nil
}

func (h *AuditHandler) RegisterRoutes(api *gin.RouterGroup, sessionMiddleware *SessionMiddleware) error {
	if api == nil {
		return errors.New("api router group is required")
	}
	if sessionMiddleware == nil {
		return errors.New("session middleware is required")
	}

	group := api.Group("/audit", sessionMiddleware.Require())
	group.GET("", h.list)

	return nil
}

type auditEntryResponse struct {
	ID             string        `json:"id"`
	ActorType      string        `json:"actor_type"`
	ActorID        *string       `json:"actor_id"`
	ActorLabel     *string       `json:"actor_label,omitempty"`
	RootEntityType string        `json:"root_entity_type"`
	RootEntityID   string        `json:"root_entity_id"`
	EntityType     string        `json:"entity_type"`
	EntityID       string        `json:"entity_id"`
	Action         string        `json:"action"`
	Changes        audit.Changes `json:"changes"`
	CreatedAt      string        `json:"created_at"`
}

func (h *AuditHandler) list(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "list audit entries")
	if !ok {
		return
	}

	root, ok := parseAuditFilterPair(c.Query("root_entity_type"), c.Query("root_entity_id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	entity, ok := parseAuditFilterPair(c.Query("entity_type"), c.Query("entity_id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	limit, offset, status, code := parseAuditPagination(c)
	if code != "" {
		abortJSON(c, status, code)
		return
	}

	result, err := h.service.List(c.Request.Context(), tenant.ID, audit.Filter{
		Root:   root,
		Entity: entity,
	}, limit, offset)
	if err != nil {
		slog.Error("list audit entries", "company_id", tenant.ID, "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return
	}

	entries := make([]auditEntryResponse, 0, len(result.Entries))
	for i := range result.Entries {
		entries = append(entries, toAuditEntryResponse(&result.Entries[i]))
	}

	c.JSON(http.StatusOK, gin.H{
		"entries": entries,
		"total":   result.Total,
		"limit":   limit,
		"offset":  offset,
	})
}

func parseAuditFilterPair(entityType, rawID string) (*audit.EntityRef, bool) {
	if entityType == "" && rawID == "" {
		return nil, true
	}
	if entityType == "" || rawID == "" {
		return nil, false
	}

	id, ok := parseRequiredUUID(rawID)
	if !ok {
		return nil, false
	}

	return &audit.EntityRef{
		Type: entityType,
		ID:   id,
	}, true
}

func parseAuditPagination(c *gin.Context) (int, int, int, string) {
	limit := defaultAuditLimit
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, http.StatusBadRequest, "invalid_request"
		}
		if parsed < 1 || parsed > maxAuditLimit {
			return 0, 0, http.StatusBadRequest, "invalid_pagination"
		}
		limit = parsed
	}

	offset := 0
	if raw := c.Query("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, http.StatusBadRequest, "invalid_request"
		}
		if parsed < 0 || parsed > math.MaxInt32 {
			return 0, 0, http.StatusBadRequest, "invalid_pagination"
		}
		offset = parsed
	}

	return limit, offset, 0, ""
}

func toAuditEntryResponse(entry *audit.LabeledEntry) auditEntryResponse {
	return auditEntryResponse{
		ID:             entry.ID.String(),
		ActorType:      string(entry.Actor.Type),
		ActorID:        auditActorID(entry.Actor),
		ActorLabel:     entry.ActorLabel,
		RootEntityType: entry.RootEntityType,
		RootEntityID:   entry.RootEntityID.String(),
		EntityType:     entry.EntityType,
		EntityID:       entry.EntityID.String(),
		Action:         entry.Action,
		Changes:        audit.NormalizeChanges(entry.Changes),
		CreatedAt:      formatRFC3339UTC(entry.CreatedAt),
	}
}

func auditActorID(actor audit.Actor) *string {
	if actor.Type == audit.ActorTypeSystem || actor.ID == "" {
		return nil
	}

	id := actor.ID
	return &id
}
