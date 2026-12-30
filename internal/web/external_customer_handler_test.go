package web_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/apikey"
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
	engine *gin.Engine
	reader *fakeCustomerReader
	auth   *fakeAPIKeyAuthenticator
	tenant *company.Company
	writer *web.ProblemWriter
}

type fakeCustomerReader struct {
	customers map[uuid.UUID]*customer.Customer
	err       error
	calls     int
	lastID    uuid.UUID
	lastScope access.Scope
}

func (r *fakeCustomerReader) GetByID(_ context.Context, id uuid.UUID, scope access.Scope) (*customer.Customer, error) {
	r.calls++
	r.lastID = id
	r.lastScope = scope
	if r.err != nil {
		return nil, r.err
	}

	found, ok := r.customers[id]
	if !ok || found.CompanyID != scope.CompanyID {
		return nil, customer.ErrNotFound
	}
	if scope.BusinessLineID != nil && found.BusinessLineID != *scope.BusinessLineID {
		return nil, customer.ErrNotFound
	}

	return found, nil
}

func newExternalCustomerTestEnv(t *testing.T, requiredScope string, spec externalTestKeySpec) *externalCustomerTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	resolver := &fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}
	writer := testProblemWriter()
	reader := &fakeCustomerReader{customers: map[uuid.UUID]*customer.Customer{}}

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

	handler, err := web.NewExternalCustomerHandler(reader, writer)
	require.NoError(t, err)

	engine := gin.New()
	engine.Use(web.RequestIDMiddleware())
	engine.Use(web.TenantMiddleware(resolver, writer))
	v1 := engine.Group("/api/external/v1", web.NewAPIKeyMiddleware(auth, writer).Require(requiredScope))
	require.NoError(t, handler.RegisterRoutes(v1))

	return &externalCustomerTestEnv{
		engine: engine,
		reader: reader,
		auth:   auth,
		tenant: tenant,
		writer: writer,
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

	t.Run("happy path returns direct object", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.reader.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), "Bearer ps_live_0123456789abcdef_secret", "0123456789abcdef0123456789abcdef")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "0123456789abcdef0123456789abcdef", rec.Header().Get("X-Request-ID"))
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
		assert.Equal(t, existing.ID, env.reader.lastID)
		assert.Equal(t, access.Scope{CompanyID: env.tenant.ID}, env.reader.lastScope)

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

		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		existing := externalSampleIndividualCustomer(env.tenant.ID, uuid.New())
		env.reader.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), "Bearer ps_live_0123456789abcdef_secret", "")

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

		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})

		rec := env.do(t, "/api/external/v1/customers/not-a-uuid", "Bearer ps_live_0123456789abcdef_secret", "")

		body := requireProblem(t, rec, http.StatusBadRequest, "invalid_request", "/api/external/v1/customers/not-a-uuid")
		require.Len(t, body.Errors, 1)
		assert.Equal(t, "id", body.Errors[0].Parameter)
		assert.Equal(t, 0, env.reader.calls)
	})

	t.Run("unknown id returns not_found", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		id := uuid.New()

		rec := env.do(t, "/api/external/v1/customers/"+id.String(), "Bearer ps_live_0123456789abcdef_secret", "")

		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external/v1/customers/"+id.String())
		assert.Equal(t, 1, env.reader.calls)
	})

	t.Run("cross-company customer returns not_found", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		existing := externalSampleCompanyCustomer(uuid.New(), uuid.New())
		env.reader.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), "Bearer ps_live_0123456789abcdef_secret", "")

		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external/v1/customers/"+existing.ID.String())
		assert.Equal(t, env.tenant.ID, env.reader.lastScope.CompanyID)
	})

	t.Run("line-scoped key accesses own line", func(t *testing.T) {
		t.Parallel()

		lineID := uuid.New()
		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{
			scopes:         []string{apikey.ScopeCustomersRead},
			businessLineID: &lineID,
		})
		existing := externalSampleCompanyCustomer(env.tenant.ID, lineID)
		env.reader.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), "Bearer ps_live_0123456789abcdef_secret", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, access.Scope{CompanyID: env.tenant.ID, BusinessLineID: &lineID}, env.reader.lastScope)
	})

	t.Run("line-scoped key cannot access another line", func(t *testing.T) {
		t.Parallel()

		lineID := uuid.New()
		otherLineID := uuid.New()
		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{
			scopes:         []string{apikey.ScopeCustomersRead},
			businessLineID: &lineID,
		})
		existing := externalSampleCompanyCustomer(env.tenant.ID, otherLineID)
		env.reader.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), "Bearer ps_live_0123456789abcdef_secret", "")

		requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external/v1/customers/"+existing.ID.String())
		assert.Equal(t, access.Scope{CompanyID: env.tenant.ID, BusinessLineID: &lineID}, env.reader.lastScope)
	})

	t.Run("missing authorization returns unauthorized", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		id := uuid.New()

		rec := env.do(t, "/api/external/v1/customers/"+id.String(), "", "")

		requireProblem(t, rec, http.StatusUnauthorized, "unauthorized", "/api/external/v1/customers/"+id.String())
		assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
		assert.Equal(t, 0, env.reader.calls)
	})

	t.Run("insufficient scope returns forbidden", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersWrite}})
		id := uuid.New()

		rec := env.do(t, "/api/external/v1/customers/"+id.String(), "Bearer ps_live_0123456789abcdef_secret", "")

		requireProblem(t, rec, http.StatusForbidden, "insufficient_scope", "/api/external/v1/customers/"+id.String())
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
		assert.Equal(t, 0, env.reader.calls)
	})

	t.Run("reader error returns internal_error", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		env.reader.err = errors.New("db down")
		id := uuid.New()

		rec := env.do(t, "/api/external/v1/customers/"+id.String(), "Bearer ps_live_0123456789abcdef_secret", "")

		requireProblem(t, rec, http.StatusInternalServerError, "internal_error", "/api/external/v1/customers/"+id.String())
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
