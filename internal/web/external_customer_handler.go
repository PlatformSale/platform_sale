package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/customer"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
)

type CustomerReader interface {
	GetByID(ctx context.Context, id uuid.UUID, scope access.Scope) (*customer.Customer, error)
}

type ExternalCustomerHandler struct {
	customers CustomerReader
	problems  *ProblemWriter
}

func NewExternalCustomerHandler(customers CustomerReader, problems *ProblemWriter) (*ExternalCustomerHandler, error) {
	if customers == nil {
		return nil, errors.New("customer reader is required")
	}

	return &ExternalCustomerHandler{
		customers: customers,
		problems:  problems,
	}, nil
}

func (h *ExternalCustomerHandler) RegisterRoutes(group *gin.RouterGroup) error {
	if group == nil {
		return errors.New("router group is required")
	}

	group.GET("/customers/:id", h.getCustomer)

	return nil
}

func (h *ExternalCustomerHandler) getCustomer(c *gin.Context) {
	logger := LoggerFromContext(c)

	id, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		h.problems.AbortWithDetail(
			c,
			http.StatusBadRequest,
			"invalid_request",
			"Customer id must be a valid UUID.",
			[]ProblemError{{
				Code:      "invalid_request",
				Detail:    "Customer id must be a valid UUID.",
				Parameter: "id",
			}},
		)
		return
	}

	tenant, ok := TenantFromContext(c)
	if !ok || tenant.ID == uuid.Nil {
		logger.Error("get external customer", "error", "tenant is missing from context")
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	key, ok := APIKeyFromContext(c)
	if !ok {
		logger.Error("get external customer", "error", "api key is missing from context")
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	scope, err := access.NewScope(tenant.ID, key.BusinessLineID)
	if err != nil {
		logger.Error("get external customer", "error", err)
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	found, err := h.customers.GetByID(c.Request.Context(), id, scope)
	if err != nil {
		if errors.Is(err, customer.ErrNotFound) {
			h.problems.Abort(c, http.StatusNotFound, "not_found")
			return
		}

		logger.Error("get external customer", "error", err)
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	c.Header("Cache-Control", noStoreCacheControl)
	c.JSON(http.StatusOK, toCustomerResponse(found))
}
