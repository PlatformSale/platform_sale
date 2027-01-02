package web

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/apikey"
	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/customer"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
)

type ExternalCustomerService interface {
	GetByID(ctx context.Context, id uuid.UUID, scope access.Scope) (*customer.Customer, error)
	CreateCompany(ctx context.Context, actor audit.Actor, input customer.CreateCompanyInput) (*customer.Customer, error)
	CreateIndividual(ctx context.Context, actor audit.Actor, input customer.CreateIndividualInput) (*customer.Customer, error)
	UpdateCompany(ctx context.Context, actor audit.Actor, id, companyID uuid.UUID, input customer.UpdateCompanyInput) (*customer.Customer, error)
	UpdateIndividual(ctx context.Context, actor audit.Actor, id, companyID uuid.UUID, input customer.UpdateIndividualInput) (*customer.Customer, error)
}

type ExternalCustomerHandler struct {
	customers  ExternalCustomerService
	middleware *APIKeyMiddleware
	problems   *ProblemWriter
}

func NewExternalCustomerHandler(customers ExternalCustomerService, middleware *APIKeyMiddleware, problems *ProblemWriter) (*ExternalCustomerHandler, error) {
	if customers == nil {
		return nil, errors.New("customer service is required")
	}
	if middleware == nil {
		return nil, errors.New("api key middleware is required")
	}

	return &ExternalCustomerHandler{
		customers:  customers,
		middleware: middleware,
		problems:   problems,
	}, nil
}

func (h *ExternalCustomerHandler) RegisterRoutes(group *gin.RouterGroup) error {
	if group == nil {
		return errors.New("router group is required")
	}

	group.GET("/customers/:id", h.middleware.Require(apikey.ScopeCustomersRead), h.getCustomer)
	group.PATCH("/customers/:id", h.middleware.Require(apikey.ScopeCustomersWrite), h.updateCustomer)
	group.POST("/customers", h.middleware.Require(apikey.ScopeCustomersWrite), h.createCustomer)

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

func (h *ExternalCustomerHandler) updateCustomer(c *gin.Context) {
	logger := LoggerFromContext(c)

	id, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		h.abortInvalidRequest(c, "id", "Customer id must be a valid UUID.")
		return
	}

	tenant, ok := TenantFromContext(c)
	if !ok || tenant.ID == uuid.Nil {
		logger.Error("update external customer", "error", "tenant is missing from context")
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	key, ok := APIKeyFromContext(c)
	if !ok {
		logger.Error("update external customer", "error", "api key is missing from context")
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	var req updateCustomerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abortInvalidRequest(c, "", "The request body is not valid JSON or does not match the expected schema.")
		return
	}

	if req.Company != nil && req.Individual != nil {
		h.abortInvalidRequest(c, "", "The request cannot include both company and individual details.")
		return
	}

	var expectedUpdatedAt *time.Time
	if req.ExpectedUpdatedAt != nil {
		parsed, parseErr := time.Parse(time.RFC3339Nano, *req.ExpectedUpdatedAt)
		if parseErr != nil || parsed.IsZero() {
			h.abortInvalidRequest(c, "expected_updated_at", "expected_updated_at must be a valid RFC 3339 timestamp.")
			return
		}
		parsed = parsed.UTC()
		expectedUpdatedAt = &parsed
	}

	var birthDate *time.Time
	if req.Individual != nil {
		parsed, ok := parseUpdateBirthDate(req.Individual.BirthDate)
		if !ok {
			h.abortInvalidRequest(c, "birth_date", "birth_date must be a valid date in YYYY-MM-DD format.")
			return
		}
		birthDate = parsed
	}

	scope, err := access.NewScope(tenant.ID, key.BusinessLineID)
	if err != nil {
		logger.Error("update external customer", "error", err)
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	found, err := h.customers.GetByID(c.Request.Context(), id, scope)
	if err != nil {
		if errors.Is(err, customer.ErrNotFound) {
			h.problems.Abort(c, http.StatusNotFound, "not_found")
			return
		}

		logger.Error("update external customer", "error", err)
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	actor := audit.APIKeyActor(key.ID)

	var updated *customer.Customer
	switch {
	case req.Company != nil:
		updated, err = h.customers.UpdateCompany(c.Request.Context(), actor, id, tenant.ID, buildUpdateCompanyInput(req, expectedUpdatedAt))
	case req.Individual != nil:
		updated, err = h.customers.UpdateIndividual(c.Request.Context(), actor, id, tenant.ID, buildUpdateIndividualInput(req, birthDate, expectedUpdatedAt))
	default:
		switch found.Kind {
		case customer.KindCompany:
			updated, err = h.customers.UpdateCompany(c.Request.Context(), actor, id, tenant.ID, buildUpdateCompanyInput(req, expectedUpdatedAt))
		case customer.KindIndividual:
			updated, err = h.customers.UpdateIndividual(c.Request.Context(), actor, id, tenant.ID, buildUpdateIndividualInput(req, birthDate, expectedUpdatedAt))
		default:
			err = customer.ErrInvalidKind
		}
	}
	if err != nil {
		writeExternalCustomerError(c, h.problems, err)
		return
	}

	c.Header("Cache-Control", noStoreCacheControl)
	c.JSON(http.StatusOK, toCustomerResponse(updated))
}

func (h *ExternalCustomerHandler) createCustomer(c *gin.Context) {
	logger := LoggerFromContext(c)

	tenant, ok := TenantFromContext(c)
	if !ok || tenant.ID == uuid.Nil {
		logger.Error("create external customer", "error", "tenant is missing from context")
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	key, ok := APIKeyFromContext(c)
	if !ok {
		logger.Error("create external customer", "error", "api key is missing from context")
		h.problems.Abort(c, http.StatusInternalServerError, "internal_error")
		return
	}

	var req createCustomerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abortInvalidRequest(c, "", "The request body is not valid JSON or does not match the expected schema.")
		return
	}

	businessLineID, ok := parseRequiredUUID(req.BusinessLineID)
	if !ok {
		h.abortInvalidRequest(c, "business_line_id", "business_line_id must be a valid UUID.")
		return
	}

	if key.BusinessLineID != nil && businessLineID != *key.BusinessLineID {
		h.problems.Abort(c, http.StatusForbidden, "insufficient_scope")
		return
	}

	actor := audit.APIKeyActor(key.ID)

	var created *customer.Customer
	var err error

	switch customer.Kind(req.Kind) {
	case customer.KindCompany:
		if req.Company == nil {
			h.abortInvalidRequest(c, "company", "The company details object is required for a company customer.")
			return
		}
		if strings.TrimSpace(req.Company.LegalName) == "" {
			h.abortInvalidRequest(c, "company.legal_name", "company.legal_name is required.")
			return
		}

		created, err = h.customers.CreateCompany(c.Request.Context(), actor, customer.CreateCompanyInput{
			CompanyID:          tenant.ID,
			BusinessLineID:     businessLineID,
			Name:               req.Name,
			Email:              req.Email,
			TaxID:              req.TaxID,
			LegalName:          req.Company.LegalName,
			LegalNameShort:     req.Company.LegalNameShort,
			RegistrationNumber: req.Company.RegistrationNumber,
			CountryCode:        req.Company.CountryCode,
		})
	case customer.KindIndividual:
		if req.Individual == nil {
			h.abortInvalidRequest(c, "individual", "The individual details object is required for an individual customer.")
			return
		}
		if strings.TrimSpace(req.Individual.FirstName) == "" {
			h.abortInvalidRequest(c, "individual.first_name", "individual.first_name is required.")
			return
		}
		if strings.TrimSpace(req.Individual.LastName) == "" {
			h.abortInvalidRequest(c, "individual.last_name", "individual.last_name is required.")
			return
		}

		var birthDate time.Time
		if req.Individual.BirthDate != nil && *req.Individual.BirthDate != "" {
			parsed, parseErr := time.Parse(birthDateFormat, *req.Individual.BirthDate)
			if parseErr != nil {
				h.abortInvalidRequest(c, "birth_date", "birth_date must be a valid date in YYYY-MM-DD format.")
				return
			}

			birthDate = parsed.UTC()
		}

		created, err = h.customers.CreateIndividual(c.Request.Context(), actor, customer.CreateIndividualInput{
			CompanyID:      tenant.ID,
			BusinessLineID: businessLineID,
			Name:           req.Name,
			Email:          req.Email,
			TaxID:          req.TaxID,
			FirstName:      req.Individual.FirstName,
			LastName:       req.Individual.LastName,
			MiddleName:     req.Individual.MiddleName,
			BirthDate:      birthDate,
		})
	case "":
		h.abortInvalidRequest(c, "kind", "Kind is required and must be company or individual.")
		return
	default:
		writeExternalCustomerError(c, h.problems, customer.ErrInvalidKind)
		return
	}
	if err != nil {
		writeExternalCustomerError(c, h.problems, err)
		return
	}

	c.Header("Cache-Control", noStoreCacheControl)
	c.Header("Location", "/api/external/v1/customers/"+created.ID.String())
	c.JSON(http.StatusCreated, toCustomerResponse(created))
}

func (h *ExternalCustomerHandler) abortInvalidRequest(c *gin.Context, parameter, detail string) {
	item := ProblemError{
		Code:   "invalid_request",
		Detail: detail,
	}
	if parameter != "" {
		item.Parameter = parameter
	}

	h.problems.AbortWithDetail(c, http.StatusBadRequest, "invalid_request", "The request is invalid.", []ProblemError{item})
}

func writeExternalCustomerError(c *gin.Context, problems *ProblemWriter, err error) {
	switch {
	case errors.Is(err, customer.ErrNotFound):
		problems.Abort(c, http.StatusNotFound, "not_found")
	case errors.Is(err, customer.ErrArchived):
		problems.Abort(c, http.StatusConflict, "archived")
	case errors.Is(err, customer.ErrUpdateConflict):
		problems.Abort(c, http.StatusConflict, "conflict")
	case errors.Is(err, customer.ErrInvalidName):
		problems.Abort(c, http.StatusUnprocessableEntity, "invalid_name")
	case errors.Is(err, customer.ErrInvalidEmail):
		problems.Abort(c, http.StatusUnprocessableEntity, "invalid_email")
	case errors.Is(err, customer.ErrInvalidTaxID):
		problems.Abort(c, http.StatusUnprocessableEntity, "invalid_tax_id")
	case errors.Is(err, customer.ErrInvalidCountryCode):
		problems.Abort(c, http.StatusUnprocessableEntity, "invalid_country_code")
	case errors.Is(err, customer.ErrInvalidKind):
		problems.Abort(c, http.StatusUnprocessableEntity, "invalid_kind")
	case errors.Is(err, customer.ErrInvalidBusinessLineID):
		problems.Abort(c, http.StatusUnprocessableEntity, "invalid_business_line_id")
	case errors.Is(err, customer.ErrEmailTaken):
		problems.Abort(c, http.StatusConflict, "email_taken")
	case errors.Is(err, customer.ErrTaxIDTaken):
		problems.Abort(c, http.StatusConflict, "tax_id_taken")
	default:
		LoggerFromContext(c).Error("external customer request failed", "error", err)
		problems.Abort(c, http.StatusInternalServerError, "internal_error")
	}
}
