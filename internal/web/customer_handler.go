package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/customer"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
)

const (
	defaultCustomersLimit = 20
	maxCustomersLimit     = 100
	birthDateFormat       = "2006-01-02"
)

type CustomerService interface {
	CreateCompany(ctx context.Context, actor audit.Actor, input customer.CreateCompanyInput) (*customer.Customer, error)
	CreateIndividual(ctx context.Context, actor audit.Actor, input customer.CreateIndividualInput) (*customer.Customer, error)
	UpdateCompany(ctx context.Context, actor audit.Actor, id, companyID uuid.UUID, input customer.UpdateCompanyInput) (*customer.Customer, error)
	UpdateIndividual(ctx context.Context, actor audit.Actor, id, companyID uuid.UUID, input customer.UpdateIndividualInput) (*customer.Customer, error)
	GetByID(ctx context.Context, id uuid.UUID, scope access.Scope) (*customer.Customer, error)
	ListByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID, limit, offset int) ([]customer.Customer, error)
	CountByBusinessLine(ctx context.Context, companyID, businessLineID uuid.UUID) (int64, error)
	TransitionState(ctx context.Context, actor audit.Actor, id, companyID uuid.UUID, next customer.State) (*customer.Customer, error)
	CreateBankAccount(ctx context.Context, actor audit.Actor, companyID, customerID uuid.UUID, input customer.CreateBankAccountInput) (*customer.BankAccount, error)
	ListBankAccounts(ctx context.Context, companyID, customerID uuid.UUID) ([]customer.BankAccount, error)
	UpdateBankAccount(ctx context.Context, actor audit.Actor, companyID, id, customerID uuid.UUID, input customer.UpdateBankAccountInput) (*customer.BankAccount, error)
	CloseBankAccount(ctx context.Context, actor audit.Actor, companyID, id, customerID uuid.UUID) (*customer.BankAccount, error)
}

type CustomerHandler struct {
	service CustomerService
}

func NewCustomerHandler(service CustomerService) (*CustomerHandler, error) {
	if service == nil {
		return nil, errors.New("customer service is required")
	}

	return &CustomerHandler{service: service}, nil
}

func (h *CustomerHandler) RegisterRoutes(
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

	group := api.Group("/customers", sessionMiddleware.Require(), csrfMiddleware.Require())
	group.GET("", h.list)
	group.POST("", h.create)
	group.GET("/:id", h.get)
	group.PATCH("/:id", h.update)
	group.PATCH("/:id/state", h.updateState)
	group.GET("/:id/bank-accounts", h.listBankAccounts)
	group.POST("/:id/bank-accounts", h.createBankAccount)
	group.PATCH("/:id/bank-accounts/:accountID", h.updateBankAccount)
	group.POST("/:id/bank-accounts/:accountID/close", h.closeBankAccount)

	return nil
}

type companyDetailsResponse struct {
	LegalName          string `json:"legal_name"`
	LegalNameShort     string `json:"legal_name_short"`
	RegistrationNumber string `json:"registration_number"`
	CountryCode        string `json:"country_code"`
}

type individualDetailsResponse struct {
	FirstName  string  `json:"first_name"`
	LastName   string  `json:"last_name"`
	MiddleName string  `json:"middle_name"`
	BirthDate  *string `json:"birth_date"`
}

type customerResponse struct {
	ID             string                     `json:"id"`
	BusinessLineID string                     `json:"business_line_id"`
	Kind           string                     `json:"kind"`
	Name           string                     `json:"name"`
	Email          string                     `json:"email"`
	TaxID          string                     `json:"tax_id"`
	State          string                     `json:"state"`
	CreatedAt      string                     `json:"created_at"`
	UpdatedAt      string                     `json:"updated_at"`
	Company        *companyDetailsResponse    `json:"company,omitempty"`
	Individual     *individualDetailsResponse `json:"individual,omitempty"`
}

type customerListItemResponse struct {
	ID             string `json:"id"`
	BusinessLineID string `json:"business_line_id"`
	Kind           string `json:"kind"`
	Name           string `json:"name"`
	Email          string `json:"email"`
	TaxID          string `json:"tax_id"`
	State          string `json:"state"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

type createCustomerRequest struct {
	BusinessLineID string                          `json:"business_line_id"`
	Kind           string                          `json:"kind"`
	Name           string                          `json:"name"`
	Email          string                          `json:"email"`
	TaxID          string                          `json:"tax_id"`
	Company        *createCompanyDetailsRequest    `json:"company"`
	Individual     *createIndividualDetailsRequest `json:"individual"`
}

type createCompanyDetailsRequest struct {
	LegalName          string `json:"legal_name"`
	LegalNameShort     string `json:"legal_name_short"`
	RegistrationNumber string `json:"registration_number"`
	CountryCode        string `json:"country_code"`
}

type createIndividualDetailsRequest struct {
	FirstName  string  `json:"first_name"`
	LastName   string  `json:"last_name"`
	MiddleName string  `json:"middle_name"`
	BirthDate  *string `json:"birth_date"`
}

type updateCustomerStateRequest struct {
	State string `json:"state"`
}

type updateCustomerRequest struct {
	Name              optionalStringField             `json:"name"`
	Email             optionalStringField             `json:"email"`
	TaxID             optionalStringField             `json:"tax_id"`
	ExpectedUpdatedAt *string                         `json:"expected_updated_at"`
	Company           *updateCompanyDetailsRequest    `json:"company"`
	Individual        *updateIndividualDetailsRequest `json:"individual"`
}

type updateCompanyDetailsRequest struct {
	LegalName          optionalStringField `json:"legal_name"`
	LegalNameShort     optionalStringField `json:"legal_name_short"`
	RegistrationNumber optionalStringField `json:"registration_number"`
	CountryCode        optionalStringField `json:"country_code"`
}

type updateIndividualDetailsRequest struct {
	FirstName  optionalStringField `json:"first_name"`
	LastName   optionalStringField `json:"last_name"`
	MiddleName optionalStringField `json:"middle_name"`
	BirthDate  optionalStringField `json:"birth_date"`
}

type createBankAccountRequest struct {
	Label                string `json:"label"`
	BankName             string `json:"bank_name"`
	BankIdentifier       string `json:"bank_identifier"`
	AccountNumber        string `json:"account_number"`
	IBAN                 string `json:"iban"`
	CorrespondentAccount string `json:"correspondent_account"`
	CurrencyCode         string `json:"currency_code"`
}

type optionalStringField struct {
	Present bool
	Value   string
}

func (f *optionalStringField) UnmarshalJSON(data []byte) error {
	f.Present = true
	if string(data) == "null" {
		f.Value = ""
		return nil
	}

	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}

	f.Value = value
	return nil
}

func (f optionalStringField) pointer() *string {
	if !f.Present {
		return nil
	}

	value := f.Value
	return &value
}

type updateBankAccountRequest struct {
	Label                optionalStringField `json:"label"`
	BankName             optionalStringField `json:"bank_name"`
	BankIdentifier       optionalStringField `json:"bank_identifier"`
	AccountNumber        optionalStringField `json:"account_number"`
	IBAN                 optionalStringField `json:"iban"`
	CorrespondentAccount optionalStringField `json:"correspondent_account"`
	CurrencyCode         optionalStringField `json:"currency_code"`
	ExpectedUpdatedAt    *string             `json:"expected_updated_at"`
}

type bankAccountResponse struct {
	ID                   string  `json:"id"`
	CustomerID           string  `json:"customer_id"`
	Label                string  `json:"label"`
	BankName             string  `json:"bank_name"`
	BankIdentifier       string  `json:"bank_identifier"`
	AccountNumber        string  `json:"account_number"`
	IBAN                 string  `json:"iban"`
	CorrespondentAccount string  `json:"correspondent_account"`
	CurrencyCode         string  `json:"currency_code"`
	State                string  `json:"state"`
	ValidFrom            string  `json:"valid_from"`
	ValidTo              *string `json:"valid_to"`
	CreatedAt            string  `json:"created_at"`
	UpdatedAt            string  `json:"updated_at"`
}

func (h *CustomerHandler) list(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "list customers")
	if !ok {
		return
	}

	businessLineID, ok := parseRequiredUUID(c.Query("business_line_id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	limit, offset, status, code := parseCustomerPagination(c)
	if code != "" {
		abortJSON(c, status, code)
		return
	}

	customers, err := h.service.ListByBusinessLine(c.Request.Context(), tenant.ID, businessLineID, limit, offset)
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	total, err := h.service.CountByBusinessLine(c.Request.Context(), tenant.ID, businessLineID)
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	items := make([]customerListItemResponse, 0, len(customers))
	for i := range customers {
		items = append(items, toCustomerListItem(&customers[i]))
	}

	c.JSON(http.StatusOK, gin.H{
		"customers": items,
		"total":     total,
		"limit":     limit,
		"offset":    offset,
	})
}

func (h *CustomerHandler) create(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "create customer")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "create customer")
	if !ok {
		return
	}

	var req createCustomerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	businessLineID, ok := parseRequiredUUID(req.BusinessLineID)
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var created *customer.Customer
	var err error

	switch customer.Kind(req.Kind) {
	case customer.KindCompany:
		if req.Company == nil {
			abortJSON(c, http.StatusBadRequest, "invalid_request")
			return
		}

		created, err = h.service.CreateCompany(c.Request.Context(), actor, customer.CreateCompanyInput{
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
			abortJSON(c, http.StatusBadRequest, "invalid_request")
			return
		}

		var birthDate time.Time
		if req.Individual.BirthDate != nil && *req.Individual.BirthDate != "" {
			parsed, parseErr := time.Parse(birthDateFormat, *req.Individual.BirthDate)
			if parseErr != nil {
				abortJSON(c, http.StatusBadRequest, "invalid_request")
				return
			}

			birthDate = parsed.UTC()
		}

		created, err = h.service.CreateIndividual(c.Request.Context(), actor, customer.CreateIndividualInput{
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
	default:
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"customer": toCustomerResponse(created)})
}

func (h *CustomerHandler) update(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "update customer")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "update customer")
	if !ok {
		return
	}

	id, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var req updateCustomerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	if req.Company != nil && req.Individual != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var expectedUpdatedAt *time.Time
	if req.ExpectedUpdatedAt != nil {
		parsed, parseErr := time.Parse(time.RFC3339Nano, *req.ExpectedUpdatedAt)
		if parseErr != nil || parsed.IsZero() {
			abortJSON(c, http.StatusBadRequest, "invalid_request")
			return
		}
		parsed = parsed.UTC()
		expectedUpdatedAt = &parsed
	}

	var birthDate *time.Time
	if req.Individual != nil {
		parsed, ok := parseUpdateBirthDate(req.Individual.BirthDate)
		if !ok {
			abortJSON(c, http.StatusBadRequest, "invalid_request")
			return
		}
		birthDate = parsed
	}

	var updated *customer.Customer
	var err error

	switch {
	case req.Company != nil:
		updated, err = h.service.UpdateCompany(c.Request.Context(), actor, id, tenant.ID, buildUpdateCompanyInput(req, expectedUpdatedAt))
	case req.Individual != nil:
		updated, err = h.service.UpdateIndividual(c.Request.Context(), actor, id, tenant.ID, buildUpdateIndividualInput(req, birthDate, expectedUpdatedAt))
	default:
		var found *customer.Customer
		found, err = h.service.GetByID(c.Request.Context(), id, access.Scope{CompanyID: tenant.ID})
		if err == nil {
			switch found.Kind {
			case customer.KindCompany:
				updated, err = h.service.UpdateCompany(c.Request.Context(), actor, id, tenant.ID, buildUpdateCompanyInput(req, expectedUpdatedAt))
			case customer.KindIndividual:
				updated, err = h.service.UpdateIndividual(c.Request.Context(), actor, id, tenant.ID, buildUpdateIndividualInput(req, birthDate, expectedUpdatedAt))
			default:
				err = customer.ErrInvalidKind
			}
		}
	}
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"customer": toCustomerResponse(updated)})
}

func buildUpdateCompanyInput(req updateCustomerRequest, expectedUpdatedAt *time.Time) customer.UpdateCompanyInput {
	input := customer.UpdateCompanyInput{
		Name:              req.Name.pointer(),
		Email:             req.Email.pointer(),
		TaxID:             req.TaxID.pointer(),
		ExpectedUpdatedAt: expectedUpdatedAt,
	}
	if req.Company != nil {
		input.LegalName = req.Company.LegalName.pointer()
		input.LegalNameShort = req.Company.LegalNameShort.pointer()
		input.RegistrationNumber = req.Company.RegistrationNumber.pointer()
		input.CountryCode = req.Company.CountryCode.pointer()
	}

	return input
}

func buildUpdateIndividualInput(req updateCustomerRequest, birthDate *time.Time, expectedUpdatedAt *time.Time) customer.UpdateIndividualInput {
	input := customer.UpdateIndividualInput{
		Name:              req.Name.pointer(),
		Email:             req.Email.pointer(),
		TaxID:             req.TaxID.pointer(),
		BirthDate:         birthDate,
		ExpectedUpdatedAt: expectedUpdatedAt,
	}
	if req.Individual != nil {
		input.FirstName = req.Individual.FirstName.pointer()
		input.LastName = req.Individual.LastName.pointer()
		input.MiddleName = req.Individual.MiddleName.pointer()
	}

	return input
}

func parseUpdateBirthDate(field optionalStringField) (*time.Time, bool) {
	if !field.Present {
		return nil, true
	}
	if field.Value == "" {
		zero := time.Time{}
		return &zero, true
	}

	parsed, err := time.Parse(birthDateFormat, field.Value)
	if err != nil {
		return nil, false
	}

	parsed = parsed.UTC()
	return &parsed, true
}

func (h *CustomerHandler) get(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "get customer")
	if !ok {
		return
	}

	id, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	found, err := h.service.GetByID(c.Request.Context(), id, access.Scope{CompanyID: tenant.ID})
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"customer": toCustomerResponse(found)})
}

func (h *CustomerHandler) updateState(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "update customer state")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "update customer state")
	if !ok {
		return
	}

	id, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var req updateCustomerStateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	updated, err := h.service.TransitionState(c.Request.Context(), actor, id, tenant.ID, customer.State(req.State))
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"customer": toCustomerResponse(updated)})
}

func (h *CustomerHandler) listBankAccounts(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "list bank accounts")
	if !ok {
		return
	}

	customerID, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	accounts, err := h.service.ListBankAccounts(c.Request.Context(), tenant.ID, customerID)
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	response := make([]bankAccountResponse, 0, len(accounts))
	for i := range accounts {
		response = append(response, toBankAccountResponse(&accounts[i]))
	}

	c.JSON(http.StatusOK, gin.H{"bank_accounts": response})
}

func (h *CustomerHandler) createBankAccount(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "create bank account")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "create bank account")
	if !ok {
		return
	}

	customerID, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var req createBankAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	created, err := h.service.CreateBankAccount(c.Request.Context(), actor, tenant.ID, customerID, customer.CreateBankAccountInput{
		Label:                req.Label,
		BankName:             req.BankName,
		BankIdentifier:       req.BankIdentifier,
		AccountNumber:        req.AccountNumber,
		IBAN:                 req.IBAN,
		CorrespondentAccount: req.CorrespondentAccount,
		CurrencyCode:         req.CurrencyCode,
	})
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"bank_account": toBankAccountResponse(created)})
}

func (h *CustomerHandler) updateBankAccount(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "update bank account")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "update bank account")
	if !ok {
		return
	}

	customerID, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	accountID, ok := parseRequiredUUID(c.Param("accountID"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var req updateBankAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	var expectedUpdatedAt *time.Time
	if req.ExpectedUpdatedAt != nil {
		parsed, parseErr := time.Parse(time.RFC3339Nano, *req.ExpectedUpdatedAt)
		if parseErr != nil || parsed.IsZero() {
			abortJSON(c, http.StatusBadRequest, "invalid_request")
			return
		}
		parsed = parsed.UTC()
		expectedUpdatedAt = &parsed
	}

	updated, err := h.service.UpdateBankAccount(c.Request.Context(), actor, tenant.ID, accountID, customerID, customer.UpdateBankAccountInput{
		Label:                req.Label.pointer(),
		BankName:             req.BankName.pointer(),
		BankIdentifier:       req.BankIdentifier.pointer(),
		AccountNumber:        req.AccountNumber.pointer(),
		IBAN:                 req.IBAN.pointer(),
		CorrespondentAccount: req.CorrespondentAccount.pointer(),
		CurrencyCode:         req.CurrencyCode.pointer(),
		ExpectedUpdatedAt:    expectedUpdatedAt,
	})
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"bank_account": toBankAccountResponse(updated)})
}

func (h *CustomerHandler) closeBankAccount(c *gin.Context) {
	tenant, ok := tenantOrInternalError(c, "close bank account")
	if !ok {
		return
	}

	actor, ok := actorFromSession(c, "close bank account")
	if !ok {
		return
	}

	customerID, ok := parseRequiredUUID(c.Param("id"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	accountID, ok := parseRequiredUUID(c.Param("accountID"))
	if !ok {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	closed, err := h.service.CloseBankAccount(c.Request.Context(), actor, tenant.ID, accountID, customerID)
	if err != nil {
		writeCustomerError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"bank_account": toBankAccountResponse(closed)})
}

func parseRequiredUUID(raw string) (uuid.UUID, bool) {
	if raw == "" {
		return uuid.Nil, false
	}

	parsed, err := uuid.Parse(raw)
	if err != nil || parsed == uuid.Nil {
		return uuid.Nil, false
	}

	return parsed, true
}

func actorFromSession(c *gin.Context, action string) (audit.Actor, bool) {
	current, ok := SessionFromContext(c)
	if !ok || current.UserID == uuid.Nil {
		slog.Error(action, "error", "current user is missing from session")
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return audit.Actor{}, false
	}

	return audit.UserActor(current.UserID), true
}

func parseCustomerPagination(c *gin.Context) (int, int, int, string) {
	limit := defaultCustomersLimit
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, http.StatusBadRequest, "invalid_request"
		}
		if parsed < 1 || parsed > maxCustomersLimit {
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

func toCustomerListItem(c *customer.Customer) customerListItemResponse {
	return customerListItemResponse{
		ID:             c.ID.String(),
		BusinessLineID: c.BusinessLineID.String(),
		Kind:           string(c.Kind),
		Name:           c.Name,
		Email:          c.Email,
		TaxID:          c.TaxID,
		State:          string(c.State),
		CreatedAt:      formatRFC3339UTC(c.CreatedAt),
		UpdatedAt:      formatRFC3339UTC(c.UpdatedAt),
	}
}

func toCustomerResponse(c *customer.Customer) customerResponse {
	response := customerResponse{
		ID:             c.ID.String(),
		BusinessLineID: c.BusinessLineID.String(),
		Kind:           string(c.Kind),
		Name:           c.Name,
		Email:          c.Email,
		TaxID:          c.TaxID,
		State:          string(c.State),
		CreatedAt:      formatRFC3339UTC(c.CreatedAt),
		UpdatedAt:      formatRFC3339UTC(c.UpdatedAt),
	}

	if c.Company != nil {
		response.Company = &companyDetailsResponse{
			LegalName:          c.Company.LegalName,
			LegalNameShort:     c.Company.LegalNameShort,
			RegistrationNumber: c.Company.RegistrationNumber,
			CountryCode:        c.Company.CountryCode,
		}
	}

	if c.Individual != nil {
		response.Individual = &individualDetailsResponse{
			FirstName:  c.Individual.FirstName,
			LastName:   c.Individual.LastName,
			MiddleName: c.Individual.MiddleName,
			BirthDate:  formatOptionalDate(c.Individual.BirthDate),
		}
	}

	return response
}

func toBankAccountResponse(a *customer.BankAccount) bankAccountResponse {
	return bankAccountResponse{
		ID:                   a.ID.String(),
		CustomerID:           a.CustomerID.String(),
		Label:                a.Label,
		BankName:             a.BankName,
		BankIdentifier:       a.BankIdentifier,
		AccountNumber:        a.AccountNumber,
		IBAN:                 a.IBAN,
		CorrespondentAccount: a.CorrespondentAccount,
		CurrencyCode:         a.CurrencyCode,
		State:                string(a.State),
		ValidFrom:            formatRFC3339UTC(a.ValidFrom),
		ValidTo:              formatOptionalTime(a.ValidTo),
		CreatedAt:            formatRFC3339UTC(a.CreatedAt),
		UpdatedAt:            formatRFC3339UTC(a.UpdatedAt),
	}
}

func formatRFC3339UTC(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func formatOptionalTime(value time.Time) *string {
	if value.IsZero() {
		return nil
	}

	formatted := formatRFC3339UTC(value)
	return &formatted
}

func formatOptionalDate(value time.Time) *string {
	if value.IsZero() {
		return nil
	}

	formatted := value.UTC().Format(birthDateFormat)
	return &formatted
}

func writeCustomerError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, customer.ErrNotFound):
		abortJSON(c, http.StatusNotFound, "not_found")
	case errors.Is(err, customer.ErrBankAccountNotFound):
		abortJSON(c, http.StatusNotFound, "bank_account_not_found")
	case errors.Is(err, customer.ErrEmailTaken):
		abortJSON(c, http.StatusConflict, "email_taken")
	case errors.Is(err, customer.ErrTaxIDTaken):
		abortJSON(c, http.StatusConflict, "tax_id_taken")
	case errors.Is(err, customer.ErrArchived):
		abortJSON(c, http.StatusConflict, "archived")
	case errors.Is(err, customer.ErrStateConflict):
		abortJSON(c, http.StatusConflict, "state_conflict")
	case errors.Is(err, customer.ErrUpdateConflict):
		abortJSON(c, http.StatusConflict, "conflict")
	case errors.Is(err, customer.ErrBankAccountUpdateConflict):
		abortJSON(c, http.StatusConflict, "conflict")
	case errors.Is(err, customer.ErrBankAccountStateConflict):
		abortJSON(c, http.StatusConflict, "bank_account_state_conflict")
	case errors.Is(err, customer.ErrInvalidName):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_name")
	case errors.Is(err, customer.ErrInvalidEmail):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_email")
	case errors.Is(err, customer.ErrInvalidTaxID):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_tax_id")
	case errors.Is(err, customer.ErrInvalidCountryCode):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_country_code")
	case errors.Is(err, customer.ErrInvalidCurrencyCode):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_currency_code")
	case errors.Is(err, customer.ErrInvalidKind):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_kind")
	case errors.Is(err, customer.ErrInvalidBusinessLineID):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_business_line_id")
	case errors.Is(err, customer.ErrInvalidState):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_state")
	case errors.Is(err, customer.ErrInvalidTransition):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_transition")
	case errors.Is(err, customer.ErrInvalidPagination):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_pagination")
	case errors.Is(err, customer.ErrInvalidBankAccountState):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_bank_account_state")
	case errors.Is(err, customer.ErrInvalidBankAccountTransition):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_transition")
	case errors.Is(err, customer.ErrInvalidBankAccount):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_bank_account")
	case errors.Is(err, customer.ErrInvalidCompanyID):
		abortJSON(c, http.StatusUnprocessableEntity, "invalid_company_id")
	default:
		slog.Error("customer request failed", "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
	}
}
