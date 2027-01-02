package web_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/apikey"
	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/customer"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type externalTestKeySpec struct {
	scopes         []string
	businessLineID *uuid.UUID
}

type externalCustomerTestEnv struct {
	engine  *gin.Engine
	service *fakeExternalCustomerService
	auth    *fakeAPIKeyAuthenticator
	tenant  *company.Company
	writer  *web.ProblemWriter
}

type fakeExternalCustomerService struct {
	customers map[uuid.UUID]*customer.Customer
	err       error
	createErr error

	getCalls  int
	lastID    uuid.UUID
	lastScope access.Scope

	createCalls    int
	lastActor      audit.Actor
	lastCompany    *customer.CreateCompanyInput
	lastIndividual *customer.CreateIndividualInput

	updateErr            error
	updateCalls          int
	lastUpdateID         uuid.UUID
	lastUpdateCompanyID  uuid.UUID
	lastUpdateActor      audit.Actor
	lastUpdateCompany    *customer.UpdateCompanyInput
	lastUpdateIndividual *customer.UpdateIndividualInput
}

func (s *fakeExternalCustomerService) GetByID(_ context.Context, id uuid.UUID, scope access.Scope) (*customer.Customer, error) {
	s.getCalls++
	s.lastID = id
	s.lastScope = scope
	if s.err != nil {
		return nil, s.err
	}

	found, ok := s.customers[id]
	if !ok || found.CompanyID != scope.CompanyID {
		return nil, customer.ErrNotFound
	}
	if scope.BusinessLineID != nil && found.BusinessLineID != *scope.BusinessLineID {
		return nil, customer.ErrNotFound
	}

	return found, nil
}

func (s *fakeExternalCustomerService) CreateCompany(_ context.Context, actor audit.Actor, input customer.CreateCompanyInput) (*customer.Customer, error) {
	s.createCalls++
	s.lastActor = actor
	s.lastCompany = &input
	if s.createErr != nil {
		return nil, s.createErr
	}

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	return &customer.Customer{
		ID:             uuid.New(),
		CompanyID:      input.CompanyID,
		BusinessLineID: input.BusinessLineID,
		Kind:           customer.KindCompany,
		Name:           input.Name,
		Email:          input.Email,
		TaxID:          input.TaxID,
		State:          customer.StateActive,
		CreatedAt:      now,
		UpdatedAt:      now,
		Company: &customer.CompanyDetails{
			LegalName:          input.LegalName,
			LegalNameShort:     input.LegalNameShort,
			RegistrationNumber: input.RegistrationNumber,
			CountryCode:        input.CountryCode,
		},
	}, nil
}

func (s *fakeExternalCustomerService) CreateIndividual(_ context.Context, actor audit.Actor, input customer.CreateIndividualInput) (*customer.Customer, error) {
	s.createCalls++
	s.lastActor = actor
	s.lastIndividual = &input
	if s.createErr != nil {
		return nil, s.createErr
	}

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	return &customer.Customer{
		ID:             uuid.New(),
		CompanyID:      input.CompanyID,
		BusinessLineID: input.BusinessLineID,
		Kind:           customer.KindIndividual,
		Name:           input.Name,
		Email:          input.Email,
		TaxID:          input.TaxID,
		State:          customer.StateActive,
		CreatedAt:      now,
		UpdatedAt:      now,
		Individual: &customer.IndividualDetails{
			FirstName:  input.FirstName,
			LastName:   input.LastName,
			MiddleName: input.MiddleName,
			BirthDate:  input.BirthDate,
		},
	}, nil
}

func (s *fakeExternalCustomerService) UpdateCompany(_ context.Context, actor audit.Actor, id, companyID uuid.UUID, input customer.UpdateCompanyInput) (*customer.Customer, error) {
	s.updateCalls++
	s.lastUpdateID = id
	s.lastUpdateCompanyID = companyID
	s.lastUpdateActor = actor
	s.lastUpdateCompany = &input
	if s.updateErr != nil {
		return nil, s.updateErr
	}

	existing, ok := s.customers[id]
	if !ok || existing.CompanyID != companyID {
		return nil, customer.ErrNotFound
	}

	updated := *existing
	if existing.Company != nil {
		details := *existing.Company
		updated.Company = &details
	}
	if err := updated.ApplyCompanyUpdate(input, time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)); err != nil {
		return nil, err
	}
	s.customers[id] = &updated

	return &updated, nil
}

func (s *fakeExternalCustomerService) UpdateIndividual(_ context.Context, actor audit.Actor, id, companyID uuid.UUID, input customer.UpdateIndividualInput) (*customer.Customer, error) {
	s.updateCalls++
	s.lastUpdateID = id
	s.lastUpdateCompanyID = companyID
	s.lastUpdateActor = actor
	s.lastUpdateIndividual = &input
	if s.updateErr != nil {
		return nil, s.updateErr
	}

	existing, ok := s.customers[id]
	if !ok || existing.CompanyID != companyID {
		return nil, customer.ErrNotFound
	}

	updated := *existing
	if existing.Individual != nil {
		details := *existing.Individual
		updated.Individual = &details
	}
	if err := updated.ApplyIndividualUpdate(input, time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)); err != nil {
		return nil, err
	}
	s.customers[id] = &updated

	return &updated, nil
}

func newExternalCustomerTestEnv(t *testing.T, spec externalTestKeySpec) *externalCustomerTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	resolver := &fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}
	writer := testProblemWriter()
	service := &fakeExternalCustomerService{customers: map[uuid.UUID]*customer.Customer{}}

	var businessLineID *uuid.UUID
	if spec.businessLineID != nil {
		line := *spec.businessLineID
		businessLineID = &line
	}
	key := &apikey.Key{
		ID:             uuid.New(),
		CompanyID:      tenant.ID,
		Name:           "CI key",
		KeyID:          "0123456789abcdef",
		Scopes:         spec.scopes,
		BusinessLineID: businessLineID,
	}
	auth := &fakeAPIKeyAuthenticator{key: key}

	handler, err := web.NewExternalCustomerHandler(service, web.NewAPIKeyMiddleware(auth, writer), writer)
	require.NoError(t, err)

	engine := gin.New()
	engine.Use(web.RequestIDMiddleware())
	engine.Use(web.TenantMiddleware(resolver, writer))
	v1 := engine.Group("/api/external/v1")
	require.NoError(t, handler.RegisterRoutes(v1))

	return &externalCustomerTestEnv{
		engine:  engine,
		service: service,
		auth:    auth,
		tenant:  tenant,
		writer:  writer,
	}
}

func (e *externalCustomerTestEnv) do(t *testing.T, path, authHeader, requestID string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "http://acme.main-domain.com"+path, nil)
	req.Host = e.tenant.Domain
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	if requestID != "" {
		req.Header.Set("X-Request-ID", requestID)
	}

	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func (e *externalCustomerTestEnv) doPost(t *testing.T, path, authHeader, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "http://acme.main-domain.com"+path, strings.NewReader(body))
	req.Host = e.tenant.Domain
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func (e *externalCustomerTestEnv) doPatch(t *testing.T, path, authHeader, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPatch, "http://acme.main-domain.com"+path, strings.NewReader(body))
	req.Host = e.tenant.Domain
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func externalSampleActiveIndividualCustomer(companyID, businessLineID uuid.UUID) *customer.Customer {
	sample := externalSampleIndividualCustomer(companyID, businessLineID)
	sample.State = customer.StateActive
	return sample
}

func externalSampleCompanyCustomer(companyID, businessLineID uuid.UUID) *customer.Customer {
	createdAt := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	return &customer.Customer{
		ID:             uuid.New(),
		CompanyID:      companyID,
		BusinessLineID: businessLineID,
		Kind:           customer.KindCompany,
		Name:           "Acme LLC",
		Email:          "billing@acme.test",
		TaxID:          "7701234567",
		State:          customer.StateActive,
		CreatedAt:      createdAt,
		UpdatedAt:      createdAt,
		Company: &customer.CompanyDetails{
			LegalName:          "Acme LLC",
			LegalNameShort:     "Acme",
			RegistrationNumber: "1234567890",
			CountryCode:        "US",
		},
	}
}

func externalSampleIndividualCustomer(companyID, businessLineID uuid.UUID) *customer.Customer {
	createdAt := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	return &customer.Customer{
		ID:             uuid.New(),
		CompanyID:      companyID,
		BusinessLineID: businessLineID,
		Kind:           customer.KindIndividual,
		Name:           "Jane Doe",
		Email:          "jane@acme.test",
		TaxID:          "",
		State:          customer.StateArchived,
		CreatedAt:      createdAt,
		UpdatedAt:      createdAt,
		Individual: &customer.IndividualDetails{
			FirstName:  "Jane",
			LastName:   "Doe",
			MiddleName: "",
			BirthDate:  time.Date(1990, 1, 31, 0, 0, 0, 0, time.UTC),
		},
	}
}

func TestExternalCustomerHandler(t *testing.T) {
	t.Parallel()

	readKey := func(env *externalCustomerTestEnv) string {
		return "Bearer ps_live_0123456789abcdef_secret"
	}

	t.Run("happy path returns direct object", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), readKey(env), "0123456789abcdef0123456789abcdef")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "0123456789abcdef0123456789abcdef", rec.Header().Get("X-Request-ID"))
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
		assert.Equal(t, existing.ID, env.service.lastID)
		assert.Equal(t, access.Scope{CompanyID: env.tenant.ID}, env.service.lastScope)

		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		_, hasWrapper := raw["customer"]
		assert.False(t, hasWrapper)

		assert.JSONEq(t, `{
			"id":"`+existing.ID.String()+`",
			"business_line_id":"`+existing.BusinessLineID.String()+`",
			"kind":"company",
			"name":"Acme LLC",
			"email":"billing@acme.test",
			"tax_id":"7701234567",
			"state":"active",
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z",
			"company":{
				"legal_name":"Acme LLC",
				"legal_name_short":"Acme",
				"registration_number":"1234567890",
				"country_code":"US"
			}
		}`, rec.Body.String())
	})

	t.Run("archived individual customer", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		existing := externalSampleIndividualCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), readKey(env), "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotEmpty(t, rec.Header().Get("X-Request-ID"))
		assert.JSONEq(t, `{
			"id":"`+existing.ID.String()+`",
			"business_line_id":"`+existing.BusinessLineID.String()+`",
			"kind":"individual",
			"name":"Jane Doe",
			"email":"jane@acme.test",
			"tax_id":"",
			"state":"archived",
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z",
			"individual":{
				"first_name":"Jane",
				"last_name":"Doe",
				"middle_name":"",
				"birth_date":"1990-01-31"
			}
		}`, rec.Body.String())
	})

	t.Run("malformed id returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})

		rec := env.do(t, "/api/external/v1/customers/not-a-uuid", readKey(env), "")

		body := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers/not-a-uuid")
		require.Len(t, body.Errors, 1)
		assert.Equal(t, "id", body.Errors[0].Parameter)
		assert.Equal(t, 0, env.service.getCalls)
	})

	t.Run("unknown id returns not_found", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		id := uuid.New()

		rec := env.do(t, "/api/external/v1/customers/"+id.String(), readKey(env), "")

		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external/v1/customers/"+id.String())
		assert.Equal(t, 1, env.service.getCalls)
	})

	t.Run("cross-company customer returns not_found", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		existing := externalSampleCompanyCustomer(uuid.New(), uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), readKey(env), "")

		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external/v1/customers/"+existing.ID.String())
		assert.Equal(t, env.tenant.ID, env.service.lastScope.CompanyID)
	})

	t.Run("line-scoped key accesses own line", func(t *testing.T) {
		t.Parallel()

		lineID := uuid.New()
		env := newExternalCustomerTestEnv(t, externalTestKeySpec{
			scopes:         []string{apikey.ScopeCustomersRead},
			businessLineID: &lineID,
		})
		existing := externalSampleCompanyCustomer(env.tenant.ID, lineID)
		env.service.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), readKey(env), "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, access.Scope{CompanyID: env.tenant.ID, BusinessLineID: &lineID}, env.service.lastScope)
	})

	t.Run("line-scoped key cannot access another line", func(t *testing.T) {
		t.Parallel()

		lineID := uuid.New()
		otherLineID := uuid.New()
		env := newExternalCustomerTestEnv(t, externalTestKeySpec{
			scopes:         []string{apikey.ScopeCustomersRead},
			businessLineID: &lineID,
		})
		existing := externalSampleCompanyCustomer(env.tenant.ID, otherLineID)
		env.service.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), readKey(env), "")

		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external/v1/customers/"+existing.ID.String())
		assert.Equal(t, access.Scope{CompanyID: env.tenant.ID, BusinessLineID: &lineID}, env.service.lastScope)
	})

	t.Run("missing authorization returns unauthorized", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		id := uuid.New()

		rec := env.do(t, "/api/external/v1/customers/"+id.String(), "", "")

		requireProblem(t, rec, http.StatusUnauthorized, "unauthorized", "/api/external/v1/customers/"+id.String())
		assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
		assert.Equal(t, 0, env.service.getCalls)
	})

	t.Run("insufficient scope returns forbidden", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersWrite}})
		id := uuid.New()

		rec := env.do(t, "/api/external/v1/customers/"+id.String(), readKey(env), "")

		requireProblem(t, rec, http.StatusForbidden, "insufficient_scope", "/api/external/v1/customers/"+id.String())
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
		assert.Equal(t, 0, env.service.getCalls)
	})

	t.Run("reader error returns internal_error", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		env.service.err = errors.New("db down")
		id := uuid.New()

		rec := env.do(t, "/api/external/v1/customers/"+id.String(), readKey(env), "")

		requireProblem(t, rec, http.StatusInternalServerError, "internal_error", "/api/external/v1/customers/"+id.String())
	})
}

func TestExternalCustomerCreate(t *testing.T) {
	t.Parallel()

	const validKeyAuth = "Bearer ps_live_0123456789abcdef_secret"

	newLineScopedEnv := func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
		lineID := uuid.New()
		env := newExternalCustomerTestEnv(t, externalTestKeySpec{
			scopes:         []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite},
			businessLineID: &lineID,
		})
		return env, lineID
	}

	writeKey := func(spec externalTestKeySpec) *externalCustomerTestEnv {
		return newExternalCustomerTestEnv(t, spec)
	}

	t.Run("creates company customer", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		line := uuid.New()
		body := `{
			"business_line_id":"` + line.String() + `",
			"kind":"company",
			"name":"Acme LLC",
			"email":"billing@acme.test",
			"tax_id":"7701234567",
			"company":{"legal_name":"Acme LLC","legal_name_short":"Acme","registration_number":"1234567890","country_code":"US"}
		}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
		assert.Equal(t, 1, env.service.createCalls)
		require.NotNil(t, env.service.lastCompany)
		assert.Equal(t, env.tenant.ID, env.service.lastCompany.CompanyID)
		assert.Equal(t, line, env.service.lastCompany.BusinessLineID)
		assert.Equal(t, "Acme LLC", env.service.lastCompany.Name)
		assert.Equal(t, "billing@acme.test", env.service.lastCompany.Email)
		assert.Equal(t, "7701234567", env.service.lastCompany.TaxID)
		assert.Equal(t, "Acme", env.service.lastCompany.LegalNameShort)
		assert.Equal(t, audit.APIKeyActor(env.auth.key.ID), env.service.lastActor)

		var created map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
		assert.NotEmpty(t, created["id"])
		assert.Equal(t, line.String(), created["business_line_id"])
		assert.Equal(t, "company", created["kind"])
		assert.Equal(t, "active", created["state"])
		assert.Equal(t, "Acme LLC", created["name"])
		assert.Equal(t, "billing@acme.test", created["email"])
		assert.Equal(t, "7701234567", created["tax_id"])
		_, hasWrapper := created["customer"]
		assert.False(t, hasWrapper)

		location := rec.Header().Get("Location")
		assert.Equal(t, "/api/external/v1/customers/"+created["id"].(string), location)
	})

	t.Run("creates individual customer with birth date", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		line := uuid.New()
		body := `{
			"business_line_id":"` + line.String() + `",
			"kind":"individual",
			"email":"jane@acme.test",
			"individual":{"first_name":"Jane","last_name":"Doe","middle_name":"A","birth_date":"1990-01-31"}
		}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		require.Equal(t, http.StatusCreated, rec.Code)
		require.NotNil(t, env.service.lastIndividual)
		assert.Equal(t, env.tenant.ID, env.service.lastIndividual.CompanyID)
		assert.Equal(t, line, env.service.lastIndividual.BusinessLineID)
		assert.Equal(t, "jane@acme.test", env.service.lastIndividual.Email)
		assert.Equal(t, "Jane", env.service.lastIndividual.FirstName)
		assert.Equal(t, "A", env.service.lastIndividual.MiddleName)
		assert.Equal(t, time.Date(1990, 1, 31, 0, 0, 0, 0, time.UTC), env.service.lastIndividual.BirthDate)
		assert.Equal(t, audit.APIKeyActor(env.auth.key.ID), env.service.lastActor)

		var created map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
		assert.Equal(t, "individual", created["kind"])
		individual := created["individual"].(map[string]any)
		assert.Equal(t, "Jane", individual["first_name"])
		assert.Equal(t, "1990-01-31", individual["birth_date"])
	})

	t.Run("creates individual customer without birth date", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		line := uuid.New()
		body := `{
			"business_line_id":"` + line.String() + `",
			"kind":"individual",
			"individual":{"first_name":"Jane","last_name":"Doe"}
		}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		require.Equal(t, http.StatusCreated, rec.Code)
		require.NotNil(t, env.service.lastIndividual)
		assert.True(t, env.service.lastIndividual.BirthDate.IsZero())

		var created map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
		individual := created["individual"].(map[string]any)
		assert.Nil(t, individual["birth_date"])
	})

	t.Run("ignores unknown fields and extra details branch", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		line := uuid.New()
		body := `{
			"business_line_id":"` + line.String() + `",
			"kind":"company",
			"unknown":"ignored",
			"company":{"legal_name":"Acme LLC","unknown_detail":"ignored"},
			"individual":{"first_name":"Ignored","last_name":"Ignored"}
		}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		require.Equal(t, http.StatusCreated, rec.Code)
		require.NotNil(t, env.service.lastCompany)
		assert.Equal(t, "Acme LLC", env.service.lastCompany.LegalName)
		assert.Equal(t, 1, env.service.createCalls)
	})

	t.Run("line-scoped key must match business line", func(t *testing.T) {
		t.Parallel()

		env, lineID := newLineScopedEnv(t)
		otherLine := uuid.New()
		body := `{
			"business_line_id":"` + otherLine.String() + `",
			"kind":"company",
			"company":{"legal_name":"Acme LLC"}
		}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		requireProblem(t, rec, http.StatusForbidden, "insufficient_scope", "/api/external/v1/customers")
		assert.Equal(t, 0, env.service.createCalls)
		assert.Equal(t, lineID, *env.auth.key.BusinessLineID)
	})

	t.Run("line-scoped key creates in its own line", func(t *testing.T) {
		t.Parallel()

		env, lineID := newLineScopedEnv(t)
		body := `{
			"business_line_id":"` + lineID.String() + `",
			"kind":"company",
			"company":{"legal_name":"Acme LLC"}
		}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		require.Equal(t, http.StatusCreated, rec.Code)
		require.NotNil(t, env.service.lastCompany)
		assert.Equal(t, lineID, env.service.lastCompany.BusinessLineID)
	})

	t.Run("missing customers:write scope returns forbidden", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		requireProblem(t, rec, http.StatusForbidden, "insufficient_scope", "/api/external/v1/customers")
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("malformed json returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, `{not json`)

		body := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers")
		require.Len(t, body.Errors, 1)
		assert.Equal(t, "invalid_request", body.Errors[0].Code)
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("missing kind returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		body := `{"business_line_id":"` + uuid.New().String() + `","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		bodyResp := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers")
		require.Len(t, bodyResp.Errors, 1)
		assert.Equal(t, "kind", bodyResp.Errors[0].Parameter)
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("missing company details returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company"}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		bodyResp := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers")
		require.Len(t, bodyResp.Errors, 1)
		assert.Equal(t, "company", bodyResp.Errors[0].Parameter)
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("missing individual details returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"individual"}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		bodyResp := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers")
		require.Len(t, bodyResp.Errors, 1)
		assert.Equal(t, "individual", bodyResp.Errors[0].Parameter)
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("missing required details fields return invalid_request", func(t *testing.T) {
		t.Parallel()

		line := uuid.New().String()
		cases := []struct {
			name      string
			body      string
			parameter string
		}{
			{
				name:      "empty company legal_name",
				body:      `{"business_line_id":"` + line + `","kind":"company","company":{}}`,
				parameter: "company.legal_name",
			},
			{
				name:      "blank company legal_name",
				body:      `{"business_line_id":"` + line + `","kind":"company","company":{"legal_name":"   "}}`,
				parameter: "company.legal_name",
			},
			{
				name:      "empty individual first_name",
				body:      `{"business_line_id":"` + line + `","kind":"individual","individual":{"last_name":"Doe"}}`,
				parameter: "individual.first_name",
			},
			{
				name:      "empty individual last_name",
				body:      `{"business_line_id":"` + line + `","kind":"individual","individual":{"first_name":"Jane"}}`,
				parameter: "individual.last_name",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
				rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, tc.body)

				bodyResp := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers")
				require.Len(t, bodyResp.Errors, 1)
				assert.Equal(t, tc.parameter, bodyResp.Errors[0].Parameter)
				assert.Equal(t, 0, env.service.createCalls)
			})
		}
	})

	t.Run("malformed birth date returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"individual","individual":{"first_name":"Jane","last_name":"Doe","birth_date":"31-01-1990"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		bodyResp := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers")
		require.Len(t, bodyResp.Errors, 1)
		assert.Equal(t, "birth_date", bodyResp.Errors[0].Parameter)
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("empty business_line_id returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		body := `{"business_line_id":"","kind":"company","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		bodyResp := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers")
		require.Len(t, bodyResp.Errors, 1)
		assert.Equal(t, "business_line_id", bodyResp.Errors[0].Parameter)
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("bad business_line_id returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		body := `{"business_line_id":"bad","kind":"company","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		bodyResp := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers")
		require.Len(t, bodyResp.Errors, 1)
		assert.Equal(t, "business_line_id", bodyResp.Errors[0].Parameter)
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("missing authorization returns unauthorized", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", "", body)

		requireProblem(t, rec, http.StatusUnauthorized, "unauthorized", "/api/external/v1/customers")
		assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("unknown kind returns invalid_kind", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"other","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		requireProblem(t, rec, http.StatusUnprocessableEntity, "invalid_kind", "/api/external/v1/customers")
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("email taken returns 409", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		env.service.createErr = customer.ErrEmailTaken
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","email":"billing@acme.test","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		requireProblem(t, rec, http.StatusConflict, "email_taken", "/api/external/v1/customers")
		assert.Equal(t, 1, env.service.createCalls)
	})

	t.Run("tax id taken returns 409", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		env.service.createErr = customer.ErrTaxIDTaken
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","tax_id":"7701234567","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		requireProblem(t, rec, http.StatusConflict, "tax_id_taken", "/api/external/v1/customers")
		assert.Equal(t, 1, env.service.createCalls)
	})

	t.Run("invalid business line returns 422", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		env.service.createErr = customer.ErrInvalidBusinessLineID
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		requireProblem(t, rec, http.StatusUnprocessableEntity, "invalid_business_line_id", "/api/external/v1/customers")
		assert.Equal(t, 1, env.service.createCalls)
	})

	t.Run("invalid name returns 422", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		env.service.createErr = customer.ErrInvalidName
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		requireProblem(t, rec, http.StatusUnprocessableEntity, "invalid_name", "/api/external/v1/customers")
		assert.Equal(t, 1, env.service.createCalls)
	})

	t.Run("domain errors map to 422", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			err  error
			code string
		}{
			{name: "invalid email", err: customer.ErrInvalidEmail, code: "invalid_email"},
			{name: "invalid tax id", err: customer.ErrInvalidTaxID, code: "invalid_tax_id"},
			{name: "invalid country code", err: customer.ErrInvalidCountryCode, code: "invalid_country_code"},
			{name: "invalid kind", err: customer.ErrInvalidKind, code: "invalid_kind"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
				env.service.createErr = tc.err
				body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","company":{"legal_name":"Acme LLC"}}`

				rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

				requireProblem(t, rec, http.StatusUnprocessableEntity, tc.code, "/api/external/v1/customers")
				assert.Equal(t, 1, env.service.createCalls)
			})
		}
	})

	t.Run("service error returns internal_error", func(t *testing.T) {
		t.Parallel()

		env := writeKey(externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
		env.service.createErr = errors.New("db down")
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","company":{"legal_name":"Acme LLC"}}`

		rec := env.doPost(t, "/api/external/v1/customers", validKeyAuth, body)

		requireProblem(t, rec, http.StatusInternalServerError, "internal_error", "/api/external/v1/customers")
		assert.Equal(t, 1, env.service.createCalls)
	})
}

func TestExternalCustomerUpdate(t *testing.T) {
	t.Parallel()

	const validKeyAuth = "Bearer ps_live_0123456789abcdef_secret"

	writeKey := func(t *testing.T) *externalCustomerTestEnv {
		return newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
	}
	customerPath := func(id uuid.UUID) string {
		return "/api/external/v1/customers/" + id.String()
	}

	t.Run("updates company top-level fields without details object", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"name":"Acme Holding","email":"new@acme.test"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
		assert.Equal(t, 1, env.service.updateCalls)
		assert.Equal(t, existing.ID, env.service.lastUpdateID)
		assert.Equal(t, env.tenant.ID, env.service.lastUpdateCompanyID)
		assert.Equal(t, audit.APIKeyActor(env.auth.key.ID), env.service.lastUpdateActor)
		require.NotNil(t, env.service.lastUpdateCompany)
		require.NotNil(t, env.service.lastUpdateCompany.Name)
		assert.Equal(t, "Acme Holding", *env.service.lastUpdateCompany.Name)
		require.NotNil(t, env.service.lastUpdateCompany.Email)
		assert.Equal(t, "new@acme.test", *env.service.lastUpdateCompany.Email)
		assert.Nil(t, env.service.lastUpdateCompany.TaxID)
		assert.Nil(t, env.service.lastUpdateCompany.ExpectedUpdatedAt)

		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		_, hasWrapper := raw["customer"]
		assert.False(t, hasWrapper)
		assert.Equal(t, existing.ID.String(), raw["id"])
		assert.Equal(t, "Acme Holding", raw["name"])
		assert.Equal(t, "new@acme.test", raw["email"])
		assert.Equal(t, "7701234567", raw["tax_id"])
	})

	t.Run("updates company details, clears optional fields and re-derives name", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{
			"name":"",
			"email":null,
			"tax_id":"",
			"company":{"legal_name":"New Legal","legal_name_short":null}
		}`)

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, env.service.lastUpdateCompany)
		require.NotNil(t, env.service.lastUpdateCompany.Name)
		assert.Equal(t, "", *env.service.lastUpdateCompany.Name)
		require.NotNil(t, env.service.lastUpdateCompany.Email)
		assert.Equal(t, "", *env.service.lastUpdateCompany.Email)
		require.NotNil(t, env.service.lastUpdateCompany.TaxID)
		assert.Equal(t, "", *env.service.lastUpdateCompany.TaxID)
		require.NotNil(t, env.service.lastUpdateCompany.LegalName)
		assert.Equal(t, "New Legal", *env.service.lastUpdateCompany.LegalName)
		require.NotNil(t, env.service.lastUpdateCompany.LegalNameShort)
		assert.Equal(t, "", *env.service.lastUpdateCompany.LegalNameShort)

		var updated map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &updated))
		assert.Equal(t, "New Legal", updated["name"])
		assert.Equal(t, "", updated["email"])
		assert.Equal(t, "", updated["tax_id"])
		company := updated["company"].(map[string]any)
		assert.Equal(t, "New Legal", company["legal_name"])
		assert.Equal(t, "", company["legal_name_short"])
	})

	t.Run("updates individual details and clears birth date", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleActiveIndividualCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{
			"name":"",
			"individual":{"first_name":"Janet","last_name":"Doe","middle_name":null,"birth_date":""}
		}`)

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, env.service.lastUpdateIndividual)
		assert.Nil(t, env.service.lastUpdateCompany)
		require.NotNil(t, env.service.lastUpdateIndividual.BirthDate)
		assert.True(t, env.service.lastUpdateIndividual.BirthDate.IsZero())
		require.NotNil(t, env.service.lastUpdateIndividual.FirstName)
		assert.Equal(t, "Janet", *env.service.lastUpdateIndividual.FirstName)
		require.NotNil(t, env.service.lastUpdateIndividual.MiddleName)
		assert.Equal(t, "", *env.service.lastUpdateIndividual.MiddleName)
		assert.Equal(t, audit.APIKeyActor(env.auth.key.ID), env.service.lastUpdateActor)

		var updated map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &updated))
		assert.Equal(t, "Janet Doe", updated["name"])
		assert.Equal(t, "jane@acme.test", updated["email"])
		individual := updated["individual"].(map[string]any)
		assert.Equal(t, "Janet", individual["first_name"])
		assert.Nil(t, individual["birth_date"])
	})

	t.Run("dispatches by fetched kind when only individual details are provided", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleActiveIndividualCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"individual":{"middle_name":"B"}}`)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.updateCalls)
		require.NotNil(t, env.service.lastUpdateIndividual)
		assert.Nil(t, env.service.lastUpdateCompany)
	})

	t.Run("forwards expected_updated_at", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"email":"new@acme.test","expected_updated_at":"2026-12-28T12:00:00Z"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, env.service.lastUpdateCompany)
		require.NotNil(t, env.service.lastUpdateCompany.ExpectedUpdatedAt)
		assert.Equal(t, time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC), *env.service.lastUpdateCompany.ExpectedUpdatedAt)
	})

	t.Run("stale expected_updated_at returns conflict", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing
		env.service.updateErr = customer.ErrUpdateConflict

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"email":"new@acme.test","expected_updated_at":"2026-12-20T00:00:00Z"}`)

		requireProblem(t, rec, http.StatusConflict, "conflict", customerPath(existing.ID))
		assert.Equal(t, 1, env.service.updateCalls)
	})

	t.Run("archived customer returns archived", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		existing.State = customer.StateArchived
		env.service.customers[existing.ID] = existing
		env.service.updateErr = customer.ErrArchived

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"email":"new@acme.test"}`)

		requireProblem(t, rec, http.StatusConflict, "archived", customerPath(existing.ID))
		assert.Equal(t, 1, env.service.updateCalls)
	})

	t.Run("kind mismatch returns invalid_kind", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"individual":{"first_name":"Jane"}}`)

		requireProblem(t, rec, http.StatusUnprocessableEntity, "invalid_kind", customerPath(existing.ID))
		assert.Equal(t, 1, env.service.updateCalls)
	})

	t.Run("both detail objects return invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"company":{"legal_name":"Acme"},"individual":{"first_name":"Jane","last_name":"Doe"}}`)

		requireProblem(t, rec, http.StatusBadRequest, "invalid_request", customerPath(existing.ID))
		assert.Equal(t, 0, env.service.getCalls)
		assert.Equal(t, 0, env.service.updateCalls)
	})

	t.Run("malformed id returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)

		rec := env.doPatch(t, "/api/external/v1/customers/not-a-uuid", validKeyAuth, `{}`)

		body := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers/not-a-uuid")
		require.Len(t, body.Errors, 1)
		assert.Equal(t, "id", body.Errors[0].Parameter)
		assert.Equal(t, 0, env.service.getCalls)
	})

	t.Run("malformed json returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{not json`)

		body := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", customerPath(existing.ID))
		require.Len(t, body.Errors, 1)
		assert.Equal(t, "invalid_request", body.Errors[0].Code)
		assert.Equal(t, 0, env.service.getCalls)
	})

	t.Run("invalid expected_updated_at returns invalid_request", func(t *testing.T) {
		t.Parallel()

		cases := []string{"not-a-timestamp", "0001-01-01T00:00:00Z"}
		for _, raw := range cases {
			t.Run(raw, func(t *testing.T) {
				t.Parallel()

				env := writeKey(t)
				existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
				env.service.customers[existing.ID] = existing

				rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"expected_updated_at":"`+raw+`"}`)

				body := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", customerPath(existing.ID))
				require.Len(t, body.Errors, 1)
				assert.Equal(t, "expected_updated_at", body.Errors[0].Parameter)
				assert.Equal(t, 0, env.service.getCalls)
			})
		}
	})

	t.Run("invalid birth_date returns invalid_request", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleActiveIndividualCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"individual":{"birth_date":"31-01-1990"}}`)

		body := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", customerPath(existing.ID))
		require.Len(t, body.Errors, 1)
		assert.Equal(t, "birth_date", body.Errors[0].Parameter)
		assert.Equal(t, 0, env.service.getCalls)
	})

	t.Run("unknown id returns not_found", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		id := uuid.New()

		rec := env.doPatch(t, customerPath(id), validKeyAuth, `{"email":"new@acme.test"}`)

		requireProblem(t, rec, http.StatusNotFound, "not_found", customerPath(id))
		assert.Equal(t, 1, env.service.getCalls)
		assert.Equal(t, 0, env.service.updateCalls)
	})

	t.Run("cross-company customer returns not_found", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(uuid.New(), uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"email":"new@acme.test"}`)

		requireProblem(t, rec, http.StatusNotFound, "not_found", customerPath(existing.ID))
		assert.Equal(t, 0, env.service.updateCalls)
	})

	t.Run("line-scoped key updates own line", func(t *testing.T) {
		t.Parallel()

		lineID := uuid.New()
		env := newExternalCustomerTestEnv(t, externalTestKeySpec{
			scopes:         []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite},
			businessLineID: &lineID,
		})
		existing := externalSampleCompanyCustomer(env.tenant.ID, lineID)
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"email":"new@acme.test"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, access.Scope{CompanyID: env.tenant.ID, BusinessLineID: &lineID}, env.service.lastScope)
		assert.Equal(t, env.tenant.ID, env.service.lastUpdateCompanyID)
		assert.Equal(t, 1, env.service.updateCalls)
	})

	t.Run("line-scoped key cannot update another line", func(t *testing.T) {
		t.Parallel()

		lineID := uuid.New()
		otherLineID := uuid.New()
		env := newExternalCustomerTestEnv(t, externalTestKeySpec{
			scopes:         []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite},
			businessLineID: &lineID,
		})
		existing := externalSampleCompanyCustomer(env.tenant.ID, otherLineID)
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"email":"new@acme.test"}`)

		requireProblem(t, rec, http.StatusNotFound, "not_found", customerPath(existing.ID))
		assert.Equal(t, access.Scope{CompanyID: env.tenant.ID, BusinessLineID: &lineID}, env.service.lastScope)
		assert.Equal(t, 0, env.service.updateCalls)
	})

	t.Run("missing customers:write scope returns forbidden", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"email":"new@acme.test"}`)

		requireProblem(t, rec, http.StatusForbidden, "insufficient_scope", customerPath(existing.ID))
		assert.Equal(t, 0, env.service.getCalls)
		assert.Equal(t, 0, env.service.updateCalls)
	})

	t.Run("missing authorization returns unauthorized", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), "", `{"email":"new@acme.test"}`)

		requireProblem(t, rec, http.StatusUnauthorized, "unauthorized", customerPath(existing.ID))
		assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
		assert.Equal(t, 0, env.service.getCalls)
	})

	t.Run("unknown fields are ignored", func(t *testing.T) {
		t.Parallel()

		env := writeKey(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{
			"unknown":"ignored",
			"email":"new@acme.test",
			"company":{"legal_name":"Acme LLC","unknown_detail":"ignored"}
		}`)

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, env.service.lastUpdateCompany)
		require.NotNil(t, env.service.lastUpdateCompany.Email)
		assert.Equal(t, "new@acme.test", *env.service.lastUpdateCompany.Email)
		require.NotNil(t, env.service.lastUpdateCompany.LegalName)
		assert.Equal(t, "Acme LLC", *env.service.lastUpdateCompany.LegalName)
	})

	t.Run("update error mapping", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{name: "not found", err: customer.ErrNotFound, status: http.StatusNotFound, code: "not_found"},
			{name: "archived", err: customer.ErrArchived, status: http.StatusConflict, code: "archived"},
			{name: "conflict", err: customer.ErrUpdateConflict, status: http.StatusConflict, code: "conflict"},
			{name: "email taken", err: customer.ErrEmailTaken, status: http.StatusConflict, code: "email_taken"},
			{name: "tax id taken", err: customer.ErrTaxIDTaken, status: http.StatusConflict, code: "tax_id_taken"},
			{name: "invalid name", err: customer.ErrInvalidName, status: http.StatusUnprocessableEntity, code: "invalid_name"},
			{name: "invalid email", err: customer.ErrInvalidEmail, status: http.StatusUnprocessableEntity, code: "invalid_email"},
			{name: "invalid tax id", err: customer.ErrInvalidTaxID, status: http.StatusUnprocessableEntity, code: "invalid_tax_id"},
			{name: "invalid country code", err: customer.ErrInvalidCountryCode, status: http.StatusUnprocessableEntity, code: "invalid_country_code"},
			{name: "invalid kind", err: customer.ErrInvalidKind, status: http.StatusUnprocessableEntity, code: "invalid_kind"},
			{name: "internal", err: errors.New("db down"), status: http.StatusInternalServerError, code: "internal_error"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := writeKey(t)
				existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
				env.service.customers[existing.ID] = existing
				env.service.updateErr = tc.err

				rec := env.doPatch(t, customerPath(existing.ID), validKeyAuth, `{"email":"new@acme.test"}`)

				requireProblem(t, rec, tc.status, tc.code, customerPath(existing.ID))
				assert.Equal(t, 1, env.service.updateCalls)
			})
		}
	})
}

func TestExternalPathAwareErrors(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	active := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	inactive := &company.Company{ID: uuid.New(), Domain: "pending.main-domain.com", State: company.StatePending}
	resolver := &fakeTenantResolver{companies: map[string]*company.Company{
		active.Domain:   active,
		inactive.Domain: inactive,
	}}
	writer := testProblemWriter()

	engine := gin.New()
	engine.Use(web.RequestIDMiddleware())
	engine.Use(web.RecoveryMiddleware(writer))
	engine.Use(web.TenantMiddleware(resolver, writer))
	engine.GET("/api/external/v1/panic", func(*gin.Context) { panic("boom") })
	engine.GET("/panic-office", func(*gin.Context) { panic("boom") })
	web.RegisterAPINotFound(engine, writer)

	request := func(host, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		req.Host = host
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	t.Run("unknown tenant on external path", func(t *testing.T) {
		t.Parallel()

		id := uuid.New()
		rec := request("unknown.main-domain.com", "/api/external/v1/customers/"+id.String())
		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external/v1/customers/"+id.String())
	})

	t.Run("inactive tenant on external path", func(t *testing.T) {
		t.Parallel()

		rec := request(inactive.Domain, "/api/external")
		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external")
	})

	t.Run("missing external route", func(t *testing.T) {
		t.Parallel()

		rec := request(active.Domain, "/api/external/v1/unknown")
		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external/v1/unknown")
	})

	t.Run("exact external prefix missing route", func(t *testing.T) {
		t.Parallel()

		rec := request(active.Domain, "/api/external")
		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external")
	})

	t.Run("non-external API keeps legacy format", func(t *testing.T) {
		t.Parallel()

		rec := request(active.Domain, "/api/office/unknown")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.JSONEq(t, `{"error":"not_found"}`, rec.Body.String())
		assert.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))
		assert.Empty(t, rec.Header().Get("Cache-Control"))
	})

	t.Run("recovery on external path", func(t *testing.T) {
		t.Parallel()

		rec := request(active.Domain, "/api/external/v1/panic")
		requireProblem(t, rec, http.StatusInternalServerError, "internal_error", "/api/external/v1/panic")
	})

	t.Run("recovery outside external API stays unchanged", func(t *testing.T) {
		t.Parallel()

		rec := request(active.Domain, "/panic-office")
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Empty(t, rec.Body.String())
		assert.Empty(t, rec.Header().Get("Content-Type"))
	})
}
