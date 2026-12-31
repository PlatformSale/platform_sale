package web_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/customer"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type customerTestEnv struct {
	engine        *gin.Engine
	service       *fakeCustomerService
	authenticator *fakeAuthenticator
	tenant        *company.Company
	codec         *csrf.Codec
}

func newCustomerTestEnv(t *testing.T) *customerTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	current := &session.Session{ID: uuid.New(), UserID: uuid.New(), CompanyID: tenant.ID, ExpiresAt: time.Now().Add(time.Hour)}
	service := &fakeCustomerService{}
	env := &customerTestEnv{
		service:       service,
		authenticator: &fakeAuthenticator{current: current},
		tenant:        tenant,
	}

	codec, err := csrf.New([][]byte{[]byte("0123456789abcdef0123456789abcdef")}, time.Hour, nil)
	require.NoError(t, err)
	env.codec = codec

	handler, err := web.NewCustomerHandler(service)
	require.NoError(t, err)

	engine := gin.New()
	api := engine.Group("/api/office")
	api.Use(web.TenantMiddleware(&fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}, testProblemWriter()))
	require.NoError(t, handler.RegisterRoutes(
		api,
		web.NewSessionMiddleware(env.authenticator, true),
		web.NewCSRFMiddleware(codec, true),
	))
	env.engine = engine

	return env
}

func (e *customerTestEnv) sessionUserID() uuid.UUID {
	return e.authenticator.current.UserID
}

func (e *customerTestEnv) do(t *testing.T, method, path, body string, authenticated, withCSRF bool) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, "http://acme.main-domain.com"+path, strings.NewReader(body))
	req.Host = e.tenant.Domain
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if authenticated {
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "session-token"})
	}
	if withCSRF {
		token, err := e.codec.Issue()
		require.NoError(t, err)
		req.Header.Set("X-CSRF-Token", token)
		req.AddCookie(&http.Cookie{Name: "__Host-csrf", Value: token})
	}

	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

type fakeCustomerService struct {
	createCompanyCalls int
	createCompanyActor audit.Actor
	createCompanyInput customer.CreateCompanyInput
	createCompanyRes   *customer.Customer
	createCompanyErr   error

	createIndividualCalls int
	createIndividualActor audit.Actor
	createIndividualInput customer.CreateIndividualInput
	createIndividualRes   *customer.Customer
	createIndividualErr   error

	updateCompanyCalls int
	updateCompanyActor audit.Actor
	updateCompanyID    uuid.UUID
	updateCompanyRes   *customer.Customer
	updateCompanyErr   error
	updateCompanyInput customer.UpdateCompanyInput

	updateIndividualCalls int
	updateIndividualActor audit.Actor
	updateIndividualID    uuid.UUID
	updateIndividualRes   *customer.Customer
	updateIndividualErr   error
	updateIndividualInput customer.UpdateIndividualInput

	getByIDCalls int
	getByIDID    uuid.UUID
	getByIDScope access.Scope
	getByIDRes   *customer.Customer
	getByIDErr   error

	listCalls          int
	listCompanyID      uuid.UUID
	listBusinessLineID uuid.UUID
	listLimit          int
	listOffset         int
	listRes            []customer.Customer
	listErr            error

	countCalls          int
	countCompanyID      uuid.UUID
	countBusinessLineID uuid.UUID
	countRes            int64
	countErr            error

	transitionCalls     int
	transitionActor     audit.Actor
	transitionID        uuid.UUID
	transitionCompanyID uuid.UUID
	transitionNext      customer.State
	transitionRes       *customer.Customer
	transitionErr       error

	createBankAccountCalls     int
	createBankAccountActor     audit.Actor
	createBankAccountCompanyID uuid.UUID
	createBankAccountCustomer  uuid.UUID
	createBankAccountInput     customer.CreateBankAccountInput
	createBankAccountRes       *customer.BankAccount
	createBankAccountErr       error

	listBankAccountsCalls     int
	listBankAccountsCompanyID uuid.UUID
	listBankAccountsCustomer  uuid.UUID
	listBankAccountsRes       []customer.BankAccount
	listBankAccountsErr       error

	updateBankAccountCalls     int
	updateBankAccountActor     audit.Actor
	updateBankAccountCompanyID uuid.UUID
	updateBankAccountID        uuid.UUID
	updateBankAccountCustomer  uuid.UUID
	updateBankAccountInput     customer.UpdateBankAccountInput
	updateBankAccountRes       *customer.BankAccount
	updateBankAccountErr       error

	closeBankAccountCalls     int
	closeBankAccountActor     audit.Actor
	closeBankAccountCompanyID uuid.UUID
	closeBankAccountID        uuid.UUID
	closeBankAccountCustomer  uuid.UUID
	closeBankAccountRes       *customer.BankAccount
	closeBankAccountErr       error
}

func (s *fakeCustomerService) CreateCompany(_ context.Context, actor audit.Actor, input customer.CreateCompanyInput) (*customer.Customer, error) {
	s.createCompanyCalls++
	s.createCompanyActor = actor
	s.createCompanyInput = input
	if s.createCompanyErr != nil {
		return nil, s.createCompanyErr
	}

	return s.createCompanyRes, nil
}

func (s *fakeCustomerService) CreateIndividual(_ context.Context, actor audit.Actor, input customer.CreateIndividualInput) (*customer.Customer, error) {
	s.createIndividualCalls++
	s.createIndividualActor = actor
	s.createIndividualInput = input
	if s.createIndividualErr != nil {
		return nil, s.createIndividualErr
	}

	return s.createIndividualRes, nil
}

func (s *fakeCustomerService) UpdateCompany(_ context.Context, actor audit.Actor, id, _ uuid.UUID, input customer.UpdateCompanyInput) (*customer.Customer, error) {
	s.updateCompanyCalls++
	s.updateCompanyActor = actor
	s.updateCompanyID = id
	s.updateCompanyInput = input
	if s.updateCompanyErr != nil {
		return nil, s.updateCompanyErr
	}

	return s.updateCompanyRes, nil
}

func (s *fakeCustomerService) UpdateIndividual(_ context.Context, actor audit.Actor, id, _ uuid.UUID, input customer.UpdateIndividualInput) (*customer.Customer, error) {
	s.updateIndividualCalls++
	s.updateIndividualActor = actor
	s.updateIndividualID = id
	s.updateIndividualInput = input
	if s.updateIndividualErr != nil {
		return nil, s.updateIndividualErr
	}

	return s.updateIndividualRes, nil
}

func (s *fakeCustomerService) GetByID(_ context.Context, id uuid.UUID, scope access.Scope) (*customer.Customer, error) {
	s.getByIDCalls++
	s.getByIDID = id
	s.getByIDScope = scope
	if s.getByIDErr != nil {
		return nil, s.getByIDErr
	}

	return s.getByIDRes, nil
}

func (s *fakeCustomerService) ListByBusinessLine(_ context.Context, companyID, businessLineID uuid.UUID, limit, offset int) ([]customer.Customer, error) {
	s.listCalls++
	s.listCompanyID = companyID
	s.listBusinessLineID = businessLineID
	s.listLimit = limit
	s.listOffset = offset
	if s.listErr != nil {
		return nil, s.listErr
	}

	return s.listRes, nil
}

func (s *fakeCustomerService) CountByBusinessLine(_ context.Context, companyID, businessLineID uuid.UUID) (int64, error) {
	s.countCalls++
	s.countCompanyID = companyID
	s.countBusinessLineID = businessLineID
	if s.countErr != nil {
		return 0, s.countErr
	}

	return s.countRes, nil
}

func (s *fakeCustomerService) TransitionState(_ context.Context, actor audit.Actor, id, companyID uuid.UUID, next customer.State) (*customer.Customer, error) {
	s.transitionCalls++
	s.transitionActor = actor
	s.transitionID = id
	s.transitionCompanyID = companyID
	s.transitionNext = next
	if s.transitionErr != nil {
		return nil, s.transitionErr
	}

	return s.transitionRes, nil
}

func (s *fakeCustomerService) CreateBankAccount(_ context.Context, actor audit.Actor, companyID, customerID uuid.UUID, input customer.CreateBankAccountInput) (*customer.BankAccount, error) {
	s.createBankAccountCalls++
	s.createBankAccountActor = actor
	s.createBankAccountCompanyID = companyID
	s.createBankAccountCustomer = customerID
	s.createBankAccountInput = input
	if s.createBankAccountErr != nil {
		return nil, s.createBankAccountErr
	}

	return s.createBankAccountRes, nil
}

func (s *fakeCustomerService) ListBankAccounts(_ context.Context, companyID, customerID uuid.UUID) ([]customer.BankAccount, error) {
	s.listBankAccountsCalls++
	s.listBankAccountsCompanyID = companyID
	s.listBankAccountsCustomer = customerID
	if s.listBankAccountsErr != nil {
		return nil, s.listBankAccountsErr
	}

	return s.listBankAccountsRes, nil
}

func (s *fakeCustomerService) UpdateBankAccount(_ context.Context, actor audit.Actor, companyID, id, customerID uuid.UUID, input customer.UpdateBankAccountInput) (*customer.BankAccount, error) {
	s.updateBankAccountCalls++
	s.updateBankAccountActor = actor
	s.updateBankAccountCompanyID = companyID
	s.updateBankAccountID = id
	s.updateBankAccountCustomer = customerID
	s.updateBankAccountInput = input
	if s.updateBankAccountErr != nil {
		return nil, s.updateBankAccountErr
	}

	return s.updateBankAccountRes, nil
}

func (s *fakeCustomerService) CloseBankAccount(_ context.Context, actor audit.Actor, companyID, id, customerID uuid.UUID) (*customer.BankAccount, error) {
	s.closeBankAccountCalls++
	s.closeBankAccountActor = actor
	s.closeBankAccountCompanyID = companyID
	s.closeBankAccountID = id
	s.closeBankAccountCustomer = customerID
	if s.closeBankAccountErr != nil {
		return nil, s.closeBankAccountErr
	}

	return s.closeBankAccountRes, nil
}

func testStringPtr(value string) *string {
	return &value
}

func testTimePtr(value time.Time) *time.Time {
	return &value
}

func sampleCustomer() *customer.Customer {
	createdAt := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	return &customer.Customer{
		ID:             uuid.New(),
		CompanyID:      uuid.New(),
		BusinessLineID: uuid.New(),
		Kind:           customer.KindCompany,
		Name:           "Acme LLC",
		Email:          "billing@acme.test",
		TaxID:          "",
		State:          customer.StateActive,
		CreatedAt:      createdAt,
		UpdatedAt:      createdAt,
	}
}

func TestCustomerHandlerList(t *testing.T) {
	t.Parallel()

	c := sampleCustomer()

	t.Run("defaults", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		env.service.listRes = []customer.Customer{*c}
		env.service.countRes = 42

		rec := env.do(t, http.MethodGet, "/api/office/customers?business_line_id="+c.BusinessLineID.String(), "", true, false)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.listCalls)
		assert.Equal(t, env.tenant.ID, env.service.listCompanyID)
		assert.Equal(t, c.BusinessLineID, env.service.listBusinessLineID)
		assert.Equal(t, 20, env.service.listLimit)
		assert.Equal(t, 0, env.service.listOffset)
		assert.Equal(t, 1, env.service.countCalls)
		assert.Equal(t, env.tenant.ID, env.service.countCompanyID)
		assert.Equal(t, c.BusinessLineID, env.service.countBusinessLineID)

		var body struct {
			Customers []map[string]any `json:"customers"`
			Total     int64            `json:"total"`
			Limit     int              `json:"limit"`
			Offset    int              `json:"offset"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, int64(42), body.Total)
		assert.Equal(t, 20, body.Limit)
		assert.Equal(t, 0, body.Offset)
		require.Len(t, body.Customers, 1)
		_, hasCompany := body.Customers[0]["company"]
		assert.False(t, hasCompany)

		assert.JSONEq(t, `{
			"customers": [{
				"id": "`+c.ID.String()+`",
				"business_line_id": "`+c.BusinessLineID.String()+`",
				"kind": "company",
				"name": "Acme LLC",
				"email": "billing@acme.test",
				"tax_id": "",
				"state": "active",
				"created_at": "2026-12-28T12:00:00Z",
				"updated_at": "2026-12-28T12:00:00Z"
			}],
			"total": 42,
			"limit": 20,
			"offset": 0
		}`, rec.Body.String())
	})

	t.Run("custom pagination", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		env.service.listRes = nil

		rec := env.do(t, http.MethodGet, "/api/office/customers?business_line_id="+c.BusinessLineID.String()+"&limit=5&offset=10", "", true, false)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 5, env.service.listLimit)
		assert.Equal(t, 10, env.service.listOffset)
		assert.JSONEq(t, `{"customers":[],"total":0,"limit":5,"offset":10}`, rec.Body.String())
	})

	t.Run("invalid requests", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			path string
			code string
		}{
			{name: "missing business line", path: "/api/office/customers", code: "invalid_request"},
			{name: "invalid business line uuid", path: "/api/office/customers?business_line_id=bad", code: "invalid_request"},
			{name: "nil business line uuid", path: "/api/office/customers?business_line_id=" + uuid.Nil.String(), code: "invalid_request"},
			{name: "non-integer limit", path: "/api/office/customers?business_line_id=" + c.BusinessLineID.String() + "&limit=x", code: "invalid_request"},
			{name: "non-integer offset", path: "/api/office/customers?business_line_id=" + c.BusinessLineID.String() + "&offset=x", code: "invalid_request"},
			{name: "zero limit", path: "/api/office/customers?business_line_id=" + c.BusinessLineID.String() + "&limit=0", code: "invalid_pagination"},
			{name: "limit too large", path: "/api/office/customers?business_line_id=" + c.BusinessLineID.String() + "&limit=101", code: "invalid_pagination"},
			{name: "negative offset", path: "/api/office/customers?business_line_id=" + c.BusinessLineID.String() + "&offset=-1", code: "invalid_pagination"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newCustomerTestEnv(t)
				rec := env.do(t, http.MethodGet, tc.path, "", true, false)

				assert.Equal(t, http.StatusBadRequest, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
				assert.Equal(t, 0, env.service.listCalls)
			})
		}
	})

	t.Run("service error mapping", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		env.service.listErr = customer.ErrInvalidPagination

		rec := env.do(t, http.MethodGet, "/api/office/customers?business_line_id="+c.BusinessLineID.String(), "", true, false)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_pagination"}`, rec.Body.String())
	})

	t.Run("requires session", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		rec := env.do(t, http.MethodGet, "/api/office/customers?business_line_id="+c.BusinessLineID.String(), "", false, false)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func TestCustomerHandlerCreate(t *testing.T) {
	t.Parallel()

	t.Run("company", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		created := sampleCustomer()
		created.Company = &customer.CompanyDetails{
			LegalName:          "Acme LLC",
			LegalNameShort:     "",
			RegistrationNumber: "",
			CountryCode:        "US",
		}
		env.service.createCompanyRes = created

		businessLineID := uuid.New()
		body := `{
			"business_line_id":"` + businessLineID.String() + `",
			"kind":"company",
			"name":"",
			"email":"billing@acme.test",
			"tax_id":"",
			"company":{
				"legal_name":"Acme LLC",
				"legal_name_short":"",
				"registration_number":"",
				"country_code":"US"
			}
		}`
		rec := env.do(t, http.MethodPost, "/api/office/customers", body, true, true)

		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, 1, env.service.createCompanyCalls)
		assert.Equal(t, 0, env.service.createIndividualCalls)
		assert.Equal(t, customer.CreateCompanyInput{
			CompanyID:          env.tenant.ID,
			BusinessLineID:     businessLineID,
			Name:               "",
			Email:              "billing@acme.test",
			TaxID:              "",
			LegalName:          "Acme LLC",
			LegalNameShort:     "",
			RegistrationNumber: "",
			CountryCode:        "US",
		}, env.service.createCompanyInput)

		assert.JSONEq(t, `{"customer":{
			"id":"`+created.ID.String()+`",
			"business_line_id":"`+created.BusinessLineID.String()+`",
			"kind":"company",
			"name":"Acme LLC",
			"email":"billing@acme.test",
			"tax_id":"",
			"state":"active",
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z",
			"company":{
				"legal_name":"Acme LLC",
				"legal_name_short":"",
				"registration_number":"",
				"country_code":"US"
			}
		}}`, rec.Body.String())
	})

	t.Run("individual", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		birthDate := time.Date(1990, 1, 31, 0, 0, 0, 0, time.UTC)
		created := sampleCustomer()
		created.Kind = customer.KindIndividual
		created.Name = "Jane Doe"
		created.Individual = &customer.IndividualDetails{
			FirstName:  "Jane",
			LastName:   "Doe",
			MiddleName: "",
			BirthDate:  birthDate,
		}
		env.service.createIndividualRes = created

		businessLineID := uuid.New()
		body := `{
			"business_line_id":"` + businessLineID.String() + `",
			"kind":"individual",
			"individual":{
				"first_name":"Jane",
				"last_name":"Doe",
				"middle_name":"",
				"birth_date":"1990-01-31"
			}
		}`
		rec := env.do(t, http.MethodPost, "/api/office/customers", body, true, true)

		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, 1, env.service.createIndividualCalls)
		assert.Equal(t, env.tenant.ID, env.service.createIndividualInput.CompanyID)
		assert.Equal(t, businessLineID, env.service.createIndividualInput.BusinessLineID)
		assert.Equal(t, "Jane", env.service.createIndividualInput.FirstName)
		assert.Equal(t, "Doe", env.service.createIndividualInput.LastName)
		assert.Equal(t, birthDate, env.service.createIndividualInput.BirthDate)

		assert.JSONEq(t, `{"customer":{
			"id":"`+created.ID.String()+`",
			"business_line_id":"`+created.BusinessLineID.String()+`",
			"kind":"individual",
			"name":"Jane Doe",
			"email":"billing@acme.test",
			"tax_id":"",
			"state":"active",
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z",
			"individual":{
				"first_name":"Jane",
				"last_name":"Doe",
				"middle_name":"",
				"birth_date":"1990-01-31"
			}
		}}`, rec.Body.String())
	})

	t.Run("individual null birth date", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		created := sampleCustomer()
		created.Kind = customer.KindIndividual
		created.Individual = &customer.IndividualDetails{FirstName: "Jane", LastName: "Doe"}
		env.service.createIndividualRes = created

		body := `{
			"business_line_id":"` + uuid.New().String() + `",
			"kind":"individual",
			"individual":{"first_name":"Jane","last_name":"Doe","birth_date":null}
		}`
		rec := env.do(t, http.MethodPost, "/api/office/customers", body, true, true)

		require.Equal(t, http.StatusCreated, rec.Code)
		assert.True(t, env.service.createIndividualInput.BirthDate.IsZero())
		assert.JSONEq(t, `{"customer":{
			"id":"`+created.ID.String()+`",
			"business_line_id":"`+created.BusinessLineID.String()+`",
			"kind":"individual",
			"name":"Acme LLC",
			"email":"billing@acme.test",
			"tax_id":"",
			"state":"active",
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z",
			"individual":{"first_name":"Jane","last_name":"Doe","middle_name":"","birth_date":null}
		}}`, rec.Body.String())
	})

	t.Run("invalid requests", func(t *testing.T) {
		t.Parallel()

		line := uuid.New().String()
		cases := []struct {
			name string
			body string
		}{
			{name: "invalid json", body: `not-json`},
			{name: "invalid business line", body: `{"business_line_id":"bad","kind":"company","company":{"legal_name":"Acme"}}`},
			{name: "missing kind", body: `{"business_line_id":"` + line + `","company":{"legal_name":"Acme"}}`},
			{name: "unknown kind", body: `{"business_line_id":"` + line + `","kind":"other","company":{"legal_name":"Acme"}}`},
			{name: "missing company block", body: `{"business_line_id":"` + line + `","kind":"company"}`},
			{name: "missing individual block", body: `{"business_line_id":"` + line + `","kind":"individual"}`},
			{name: "malformed birth date", body: `{"business_line_id":"` + line + `","kind":"individual","individual":{"first_name":"Jane","last_name":"Doe","birth_date":"31-01-1990"}}`},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newCustomerTestEnv(t)
				rec := env.do(t, http.MethodPost, "/api/office/customers", tc.body, true, true)

				assert.Equal(t, http.StatusBadRequest, rec.Code)
				assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())
				assert.Equal(t, 0, env.service.createCompanyCalls)
				assert.Equal(t, 0, env.service.createIndividualCalls)
			})
		}
	})

	t.Run("domain errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{name: "invalid email", err: customer.ErrInvalidEmail, status: http.StatusUnprocessableEntity, code: "invalid_email"},
			{name: "invalid name", err: customer.ErrInvalidName, status: http.StatusUnprocessableEntity, code: "invalid_name"},
			{name: "invalid business line", err: customer.ErrInvalidBusinessLineID, status: http.StatusUnprocessableEntity, code: "invalid_business_line_id"},
			{name: "email taken", err: customer.ErrEmailTaken, status: http.StatusConflict, code: "email_taken"},
			{name: "conflict", err: customer.ErrUpdateConflict, status: http.StatusConflict, code: "conflict"},
			{name: "tax id taken", err: customer.ErrTaxIDTaken, status: http.StatusConflict, code: "tax_id_taken"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newCustomerTestEnv(t)
				env.service.createCompanyErr = tc.err
				body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","company":{"legal_name":"Acme"}}`
				rec := env.do(t, http.MethodPost, "/api/office/customers", body, true, true)

				assert.Equal(t, tc.status, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
			})
		}
	})

	t.Run("requires csrf", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","company":{"legal_name":"Acme"}}`

		rec := env.do(t, http.MethodPost, "/api/office/customers", body, true, false)

		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_csrf"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.createCompanyCalls)

		token, err := env.codec.Issue()
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "http://acme.main-domain.com/api/office/customers", strings.NewReader(body))
		req.Host = env.tenant.Domain
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", "wrong")
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "session-token"})
		req.AddCookie(&http.Cookie{Name: "__Host-csrf", Value: token})
		wrong := httptest.NewRecorder()
		env.engine.ServeHTTP(wrong, req)

		assert.Equal(t, http.StatusForbidden, wrong.Code)
		assert.Equal(t, 0, env.service.createCompanyCalls)
	})

	t.Run("unexpected error", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		env.service.createCompanyErr = assert.AnError
		body := `{"business_line_id":"` + uuid.New().String() + `","kind":"company","company":{"legal_name":"Acme"}}`
		rec := env.do(t, http.MethodPost, "/api/office/customers", body, true, true)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"internal_error"}`, rec.Body.String())
	})
}

func TestCustomerHandlerGet(t *testing.T) {
	t.Parallel()

	t.Run("found with individual details", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		found := sampleCustomer()
		found.Kind = customer.KindIndividual
		found.Individual = &customer.IndividualDetails{
			FirstName: "Jane",
			LastName:  "Doe",
			BirthDate: time.Date(1990, 1, 31, 0, 0, 0, 0, time.UTC),
		}
		env.service.getByIDRes = found

		rec := env.do(t, http.MethodGet, "/api/office/customers/"+found.ID.String(), "", true, false)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, found.ID, env.service.getByIDID)
		assert.Equal(t, access.Scope{CompanyID: env.tenant.ID}, env.service.getByIDScope)
		assert.JSONEq(t, `{"customer":{
			"id":"`+found.ID.String()+`",
			"business_line_id":"`+found.BusinessLineID.String()+`",
			"kind":"individual",
			"name":"Acme LLC",
			"email":"billing@acme.test",
			"tax_id":"",
			"state":"active",
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z",
			"individual":{"first_name":"Jane","last_name":"Doe","middle_name":"","birth_date":"1990-01-31"}
		}}`, rec.Body.String())
	})

	t.Run("not found", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		env.service.getByIDErr = customer.ErrNotFound
		rec := env.do(t, http.MethodGet, "/api/office/customers/"+uuid.New().String(), "", true, false)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.JSONEq(t, `{"error":"not_found"}`, rec.Body.String())
	})

	t.Run("invalid id", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		rec := env.do(t, http.MethodGet, "/api/office/customers/bad", "", true, false)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.getByIDCalls)
	})
}

func TestCustomerHandlerUpdateState(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		updated := sampleCustomer()
		updated.State = customer.StateArchived
		env.service.transitionRes = updated

		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+updated.ID.String()+"/state", `{"state":"archived"}`, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.transitionCalls)
		assert.Equal(t, updated.ID, env.service.transitionID)
		assert.Equal(t, env.tenant.ID, env.service.transitionCompanyID)
		assert.Equal(t, customer.StateArchived, env.service.transitionNext)
		assert.JSONEq(t, `{"customer":{
			"id":"`+updated.ID.String()+`",
			"business_line_id":"`+updated.BusinessLineID.String()+`",
			"kind":"company",
			"name":"Acme LLC",
			"email":"billing@acme.test",
			"tax_id":"",
			"state":"archived",
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z"
		}}`, rec.Body.String())
	})

	t.Run("restores an archived customer", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		restored := sampleCustomer()
		env.service.transitionRes = restored

		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+restored.ID.String()+"/state", `{"state":"active"}`, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.transitionCalls)
		assert.Equal(t, customer.StateActive, env.service.transitionNext)
		assert.Contains(t, rec.Body.String(), `"state":"active"`)
	})

	t.Run("errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{name: "invalid state", err: customer.ErrInvalidState, status: http.StatusUnprocessableEntity, code: "invalid_state"},
			{name: "invalid transition", err: customer.ErrInvalidTransition, status: http.StatusUnprocessableEntity, code: "invalid_transition"},
			{name: "conflict", err: customer.ErrStateConflict, status: http.StatusConflict, code: "state_conflict"},
			{name: "not found", err: customer.ErrNotFound, status: http.StatusNotFound, code: "not_found"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newCustomerTestEnv(t)
				env.service.transitionErr = tc.err
				rec := env.do(t, http.MethodPatch, "/api/office/customers/"+uuid.New().String()+"/state", `{"state":"archived"}`, true, true)

				assert.Equal(t, tc.status, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
			})
		}
	})

	t.Run("malformed body and invalid id", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+uuid.New().String()+"/state", `not-json`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(t, http.MethodPatch, "/api/office/customers/bad/state", `{"state":"archived"}`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.transitionCalls)
	})

	t.Run("requires csrf", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+uuid.New().String()+"/state", `{"state":"archived"}`, true, false)

		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_csrf"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.transitionCalls)
	})
}

func TestCustomerHandlerUpdate(t *testing.T) {
	t.Parallel()

	t.Run("company", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		updated := sampleCustomer()
		updated.Name = "Acme Updated"
		updated.Company = &customer.CompanyDetails{
			LegalName:          "Acme Updated Ltd",
			LegalNameShort:     "Acme",
			RegistrationNumber: "1234567890",
			CountryCode:        "US",
		}
		env.service.updateCompanyRes = updated

		body := `{
			"name":"Acme Updated",
			"email":"billing@acme.test",
			"tax_id":"",
			"expected_updated_at":"2026-12-28T12:00:00Z",
			"company":{
				"legal_name":"Acme Updated Ltd",
				"legal_name_short":"Acme",
				"registration_number":"1234567890",
				"country_code":"US"
			}
		}`
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+updated.ID.String(), body, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.updateCompanyCalls)
		assert.Equal(t, 0, env.service.updateIndividualCalls)
		assert.Equal(t, updated.ID, env.service.updateCompanyID)
		assert.Equal(t, customer.UpdateCompanyInput{
			Name:               testStringPtr("Acme Updated"),
			Email:              testStringPtr("billing@acme.test"),
			TaxID:              testStringPtr(""),
			LegalName:          testStringPtr("Acme Updated Ltd"),
			LegalNameShort:     testStringPtr("Acme"),
			RegistrationNumber: testStringPtr("1234567890"),
			CountryCode:        testStringPtr("US"),
			ExpectedUpdatedAt:  testTimePtr(time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)),
		}, env.service.updateCompanyInput)

		assert.JSONEq(t, `{"customer":{
			"id":"`+updated.ID.String()+`",
			"business_line_id":"`+updated.BusinessLineID.String()+`",
			"kind":"company",
			"name":"Acme Updated",
			"email":"billing@acme.test",
			"tax_id":"",
			"state":"active",
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z",
			"company":{
				"legal_name":"Acme Updated Ltd",
				"legal_name_short":"Acme",
				"registration_number":"1234567890",
				"country_code":"US"
			}
		}}`, rec.Body.String())
	})

	t.Run("individual", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		updated := sampleCustomer()
		updated.Kind = customer.KindIndividual
		updated.Name = "Jane Doe"
		updated.Individual = &customer.IndividualDetails{
			FirstName:  "Jane",
			LastName:   "Doe",
			MiddleName: "",
			BirthDate:  time.Date(1990, 1, 31, 0, 0, 0, 0, time.UTC),
		}
		env.service.updateIndividualRes = updated

		body := `{
			"name":"Jane Doe",
			"expected_updated_at":"2026-12-28T12:00:00Z",
			"individual":{
				"first_name":"Jane",
				"last_name":"Doe",
				"middle_name":"",
				"birth_date":"1990-01-31"
			}
		}`
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+updated.ID.String(), body, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.updateIndividualCalls)
		assert.Equal(t, updated.ID, env.service.updateIndividualID)
		require.NotNil(t, env.service.updateIndividualInput.Name)
		assert.Equal(t, "Jane Doe", *env.service.updateIndividualInput.Name)
		require.NotNil(t, env.service.updateIndividualInput.FirstName)
		assert.Equal(t, "Jane", *env.service.updateIndividualInput.FirstName)
		require.NotNil(t, env.service.updateIndividualInput.LastName)
		assert.Equal(t, "Doe", *env.service.updateIndividualInput.LastName)
		require.NotNil(t, env.service.updateIndividualInput.MiddleName)
		assert.Empty(t, *env.service.updateIndividualInput.MiddleName)
		require.NotNil(t, env.service.updateIndividualInput.BirthDate)
		assert.Equal(t, time.Date(1990, 1, 31, 0, 0, 0, 0, time.UTC), *env.service.updateIndividualInput.BirthDate)
		require.NotNil(t, env.service.updateIndividualInput.ExpectedUpdatedAt)
		assert.Equal(t, time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC), *env.service.updateIndividualInput.ExpectedUpdatedAt)
	})

	t.Run("preserves fractional timestamp precision", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		updated := sampleCustomer()
		updated.UpdatedAt = time.Date(2026, 12, 28, 12, 0, 0, 123456000, time.UTC)
		env.service.updateCompanyRes = updated

		body := `{
			"expected_updated_at":"2026-12-28T12:00:00.123456Z",
			"company":{"legal_name":"Acme"}
		}`
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+updated.ID.String(), body, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, env.service.updateCompanyInput.ExpectedUpdatedAt)
		assert.Equal(t, time.Date(2026, 12, 28, 12, 0, 0, 123456000, time.UTC), *env.service.updateCompanyInput.ExpectedUpdatedAt)
		assert.Contains(t, rec.Body.String(), `"updated_at":"2026-12-28T12:00:00.123456Z"`)
	})

	t.Run("common fields only uses customer kind", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		existing := sampleCustomer()
		updated := sampleCustomer()
		updated.Name = "Acme Updated"
		env.service.getByIDRes = existing
		env.service.updateCompanyRes = updated

		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+existing.ID.String(), `{"name":"Acme Updated"}`, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.getByIDCalls)
		assert.Equal(t, 1, env.service.updateCompanyCalls)
		assert.Equal(t, 0, env.service.updateIndividualCalls)
		assert.Equal(t, customer.UpdateCompanyInput{
			Name: testStringPtr("Acme Updated"),
		}, env.service.updateCompanyInput)

		individualEnv := newCustomerTestEnv(t)
		existingIndividual := sampleCustomer()
		existingIndividual.Kind = customer.KindIndividual
		updatedIndividual := *existingIndividual
		updatedIndividual.Name = "Jane Updated"
		individualEnv.service.getByIDRes = existingIndividual
		individualEnv.service.updateIndividualRes = &updatedIndividual

		rec = individualEnv.do(t, http.MethodPatch, "/api/office/customers/"+existingIndividual.ID.String(), `{"name":"Jane Updated"}`, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, individualEnv.service.getByIDCalls)
		assert.Equal(t, 0, individualEnv.service.updateCompanyCalls)
		assert.Equal(t, 1, individualEnv.service.updateIndividualCalls)
		assert.Equal(t, customer.UpdateIndividualInput{
			Name: testStringPtr("Jane Updated"),
		}, individualEnv.service.updateIndividualInput)
	})

	t.Run("partial null and empty values", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		updated := sampleCustomer()
		env.service.updateCompanyRes = updated

		body := `{
			"email":null,
			"tax_id":"",
			"company":{
				"legal_name_short":null
			}
		}`
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+updated.ID.String(), body, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Nil(t, env.service.updateCompanyInput.Name)
		require.NotNil(t, env.service.updateCompanyInput.Email)
		assert.Empty(t, *env.service.updateCompanyInput.Email)
		require.NotNil(t, env.service.updateCompanyInput.TaxID)
		assert.Empty(t, *env.service.updateCompanyInput.TaxID)
		assert.Nil(t, env.service.updateCompanyInput.LegalName)
		require.NotNil(t, env.service.updateCompanyInput.LegalNameShort)
		assert.Empty(t, *env.service.updateCompanyInput.LegalNameShort)
		assert.Nil(t, env.service.updateCompanyInput.RegistrationNumber)
		assert.Nil(t, env.service.updateCompanyInput.CountryCode)
		assert.Nil(t, env.service.updateCompanyInput.ExpectedUpdatedAt)
	})

	t.Run("partial individual fields and null birth date", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		updated := sampleCustomer()
		updated.Kind = customer.KindIndividual
		env.service.updateIndividualRes = updated

		body := `{
			"individual":{
				"first_name":"Jane",
				"birth_date":null
			}
		}`
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+updated.ID.String(), body, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Nil(t, env.service.updateIndividualInput.Name)
		assert.Nil(t, env.service.updateIndividualInput.Email)
		assert.Nil(t, env.service.updateIndividualInput.TaxID)
		require.NotNil(t, env.service.updateIndividualInput.FirstName)
		assert.Equal(t, "Jane", *env.service.updateIndividualInput.FirstName)
		assert.Nil(t, env.service.updateIndividualInput.LastName)
		assert.Nil(t, env.service.updateIndividualInput.MiddleName)
		require.NotNil(t, env.service.updateIndividualInput.BirthDate)
		assert.True(t, env.service.updateIndividualInput.BirthDate.IsZero())
		assert.Nil(t, env.service.updateIndividualInput.ExpectedUpdatedAt)
	})

	t.Run("rejects both details kinds", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+uuid.New().String(), `{"expected_updated_at":"2026-12-28T12:00:00Z","company":{"legal_name":"Acme"},"individual":{"first_name":"A","last_name":"B"}}`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.updateCompanyCalls)
		assert.Equal(t, 0, env.service.updateIndividualCalls)
	})

	t.Run("errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{name: "not found", err: customer.ErrNotFound, status: http.StatusNotFound, code: "not_found"},
			{name: "email taken", err: customer.ErrEmailTaken, status: http.StatusConflict, code: "email_taken"},
			{name: "conflict", err: customer.ErrUpdateConflict, status: http.StatusConflict, code: "conflict"},
			{name: "archived", err: customer.ErrArchived, status: http.StatusConflict, code: "archived"},
			{name: "invalid name", err: customer.ErrInvalidName, status: http.StatusUnprocessableEntity, code: "invalid_name"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newCustomerTestEnv(t)
				env.service.updateCompanyErr = tc.err
				rec := env.do(t, http.MethodPatch, "/api/office/customers/"+uuid.New().String(), `{"expected_updated_at":"2026-12-28T12:00:00Z","company":{"legal_name":"Acme"}}`, true, true)

				assert.Equal(t, tc.status, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
			})
		}
	})

	t.Run("malformed body and invalid id", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+uuid.New().String(), `not-json`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(t, http.MethodPatch, "/api/office/customers/bad", `{"expected_updated_at":"2026-12-28T12:00:00Z","company":{"legal_name":"Acme"}}`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.updateCompanyCalls)

		customerID := uuid.New()
		invalidBodies := []string{
			`{"expected_updated_at":""}`,
			`{"expected_updated_at":"bad"}`,
			`{"expected_updated_at":"0001-01-01T00:00:00Z"}`,
			`{"email":123}`,
			`{"company":{"legal_name":123}}`,
			`{"individual":{"birth_date":"bad"}}`,
		}
		for _, body := range invalidBodies {
			rec = env.do(t, http.MethodPatch, "/api/office/customers/"+customerID.String(), body, true, true)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())
		}
		assert.Equal(t, 0, env.service.updateCompanyCalls)
		assert.Equal(t, 0, env.service.updateIndividualCalls)
	})

	t.Run("requires csrf", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+uuid.New().String(), `{"company":{"legal_name":"Acme"}}`, true, false)

		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_csrf"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.updateCompanyCalls)
	})
}

func sampleBankAccount(customerID uuid.UUID) *customer.BankAccount {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	return &customer.BankAccount{ID: uuid.New(),
		CustomerID:           customerID,
		Label:                "",
		BankName:             "Test Bank",
		BankIdentifier:       "",
		AccountNumber:        "1234567890",
		IBAN:                 "",
		CorrespondentAccount: "",
		CurrencyCode:         "USD",
		State:                customer.BankAccountStateActive,
		ValidFrom:            now,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
}

func TestCustomerHandlerBankAccounts(t *testing.T) {
	t.Parallel()

	t.Run("list", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		customerID := uuid.New()
		account := sampleBankAccount(customerID)
		env.service.listBankAccountsRes = []customer.BankAccount{*account}

		rec := env.do(t, http.MethodGet, "/api/office/customers/"+customerID.String()+"/bank-accounts", "", true, false)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, env.tenant.ID, env.service.listBankAccountsCompanyID)
		assert.Equal(t, customerID, env.service.listBankAccountsCustomer)
		assert.JSONEq(t, `{"bank_accounts":[{
			"id":"`+account.ID.String()+`",
			"customer_id":"`+customerID.String()+`",
			"label":"",
			"bank_name":"Test Bank",
			"bank_identifier":"",
			"account_number":"1234567890",
			"iban":"",
			"correspondent_account":"",
			"currency_code":"USD",
			"state":"active",
			"valid_from":"2026-12-28T12:00:00Z",
			"valid_to":null,
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z"
		}]}`, rec.Body.String())
	})

	t.Run("list empty", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		rec := env.do(t, http.MethodGet, "/api/office/customers/"+uuid.New().String()+"/bank-accounts", "", true, false)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"bank_accounts":[]}`, rec.Body.String())
	})

	t.Run("create", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		customerID := uuid.New()
		created := sampleBankAccount(customerID)
		env.service.createBankAccountRes = created

		body := `{
			"label":"",
			"bank_name":"Test Bank",
			"bank_identifier":"",
			"account_number":"1234567890",
			"iban":"",
			"correspondent_account":"",
			"currency_code":"USD"
		}`
		rec := env.do(t, http.MethodPost, "/api/office/customers/"+customerID.String()+"/bank-accounts", body, true, true)

		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, audit.UserActor(env.sessionUserID()), env.service.createBankAccountActor)
		assert.Equal(t, env.tenant.ID, env.service.createBankAccountCompanyID)
		assert.Equal(t, customerID, env.service.createBankAccountCustomer)
		assert.Equal(t, customer.CreateBankAccountInput{
			BankName:      "Test Bank",
			AccountNumber: "1234567890",
			CurrencyCode:  "USD",
		}, env.service.createBankAccountInput)
		assert.JSONEq(t, `{"bank_account":{
			"id":"`+created.ID.String()+`",
			"customer_id":"`+customerID.String()+`",
			"label":"",
			"bank_name":"Test Bank",
			"bank_identifier":"",
			"account_number":"1234567890",
			"iban":"",
			"correspondent_account":"",
			"currency_code":"USD",
			"state":"active",
			"valid_from":"2026-12-28T12:00:00Z",
			"valid_to":null,
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z"
		}}`, rec.Body.String())
	})

	t.Run("close", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		customerID := uuid.New()
		closed := sampleBankAccount(customerID)
		closed.State = customer.BankAccountStateClosed
		closed.ValidTo = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
		env.service.closeBankAccountRes = closed

		rec := env.do(t, http.MethodPost, "/api/office/customers/"+customerID.String()+"/bank-accounts/"+closed.ID.String()+"/close", "", true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, env.tenant.ID, env.service.closeBankAccountCompanyID)
		assert.Equal(t, closed.ID, env.service.closeBankAccountID)
		assert.Equal(t, customerID, env.service.closeBankAccountCustomer)
		assert.Equal(t, audit.UserActor(env.sessionUserID()), env.service.closeBankAccountActor)
		assert.JSONEq(t, `{"bank_account":{
			"id":"`+closed.ID.String()+`",
			"customer_id":"`+customerID.String()+`",
			"label":"",
			"bank_name":"Test Bank",
			"bank_identifier":"",
			"account_number":"1234567890",
			"iban":"",
			"correspondent_account":"",
			"currency_code":"USD",
			"state":"closed",
			"valid_from":"2026-12-28T12:00:00Z",
			"valid_to":"2026-12-29T12:00:00Z",
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-28T12:00:00Z"
		}}`, rec.Body.String())
	})

	t.Run("update partial", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		customerID := uuid.New()
		updated := sampleBankAccount(customerID)
		updated.Label = "Updated"
		updated.UpdatedAt = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
		env.service.updateBankAccountRes = updated

		body := `{
			"label":"Updated",
			"expected_updated_at":"2026-12-28T12:00:00.123456Z"
		}`
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+customerID.String()+"/bank-accounts/"+updated.ID.String(), body, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.updateBankAccountCalls)
		assert.Equal(t, audit.UserActor(env.sessionUserID()), env.service.updateBankAccountActor)
		assert.Equal(t, env.tenant.ID, env.service.updateBankAccountCompanyID)
		assert.Equal(t, updated.ID, env.service.updateBankAccountID)
		assert.Equal(t, customerID, env.service.updateBankAccountCustomer)
		require.NotNil(t, env.service.updateBankAccountInput.Label)
		assert.Equal(t, "Updated", *env.service.updateBankAccountInput.Label)
		assert.Nil(t, env.service.updateBankAccountInput.BankName)
		assert.Nil(t, env.service.updateBankAccountInput.BankIdentifier)
		assert.Nil(t, env.service.updateBankAccountInput.AccountNumber)
		assert.Nil(t, env.service.updateBankAccountInput.IBAN)
		assert.Nil(t, env.service.updateBankAccountInput.CorrespondentAccount)
		assert.Nil(t, env.service.updateBankAccountInput.CurrencyCode)
		require.NotNil(t, env.service.updateBankAccountInput.ExpectedUpdatedAt)
		assert.Equal(t, time.Date(2026, 12, 28, 12, 0, 0, 123456000, time.UTC), *env.service.updateBankAccountInput.ExpectedUpdatedAt)
		assert.JSONEq(t, `{"bank_account":{
			"id":"`+updated.ID.String()+`",
			"customer_id":"`+customerID.String()+`",
			"label":"Updated",
			"bank_name":"Test Bank",
			"bank_identifier":"",
			"account_number":"1234567890",
			"iban":"",
			"correspondent_account":"",
			"currency_code":"USD",
			"state":"active",
			"valid_from":"2026-12-28T12:00:00Z",
			"valid_to":null,
			"created_at":"2026-12-28T12:00:00Z",
			"updated_at":"2026-12-29T12:00:00Z"
		}}`, rec.Body.String())
	})

	t.Run("update null and empty clear optional fields", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		customerID := uuid.New()
		updated := sampleBankAccount(customerID)
		env.service.updateBankAccountRes = updated

		body := `{
			"label":null,
			"bank_identifier":"",
			"expected_updated_at":null
		}`
		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+customerID.String()+"/bank-accounts/"+updated.ID.String(), body, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, env.service.updateBankAccountInput.Label)
		assert.Empty(t, *env.service.updateBankAccountInput.Label)
		require.NotNil(t, env.service.updateBankAccountInput.BankIdentifier)
		assert.Empty(t, *env.service.updateBankAccountInput.BankIdentifier)
		assert.Nil(t, env.service.updateBankAccountInput.BankName)
		assert.Nil(t, env.service.updateBankAccountInput.ExpectedUpdatedAt)
	})

	t.Run("update without expected version", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		customerID := uuid.New()
		updated := sampleBankAccount(customerID)
		env.service.updateBankAccountRes = updated

		rec := env.do(t, http.MethodPatch, "/api/office/customers/"+customerID.String()+"/bank-accounts/"+updated.ID.String(), `{"currency_code":"usd"}`, true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, env.service.updateBankAccountInput.CurrencyCode)
		assert.Equal(t, "usd", *env.service.updateBankAccountInput.CurrencyCode)
		assert.Nil(t, env.service.updateBankAccountInput.ExpectedUpdatedAt)
	})

	t.Run("error mappings", func(t *testing.T) {
		t.Parallel()

		customerID := uuid.New()
		accountID := uuid.New()

		cases := []struct {
			name   string
			setup  func(env *customerTestEnv)
			method string
			path   string
			status int
			code   string
		}{
			{
				name:   "customer not found on list",
				setup:  func(env *customerTestEnv) { env.service.listBankAccountsErr = customer.ErrNotFound },
				method: http.MethodGet,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts",
				status: http.StatusNotFound,
				code:   "not_found",
			},
			{
				name: "invalid currency code",
				setup: func(env *customerTestEnv) {
					env.service.createBankAccountErr = customer.ErrInvalidBankAccount
				},
				method: http.MethodPost,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts",
				status: http.StatusUnprocessableEntity,
				code:   "invalid_bank_account",
			},
			{
				name: "wrapped invalid currency code",
				setup: func(env *customerTestEnv) {
					env.service.createBankAccountErr = &wrappedError{inner: customer.ErrInvalidBankAccount, outer: customer.ErrInvalidCurrencyCode}
				},
				method: http.MethodPost,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts",
				status: http.StatusUnprocessableEntity,
				code:   "invalid_currency_code",
			},
			{
				name: "bank account not found on close",
				setup: func(env *customerTestEnv) {
					env.service.closeBankAccountErr = customer.ErrBankAccountNotFound
				},
				method: http.MethodPost,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts/" + accountID.String() + "/close",
				status: http.StatusNotFound,
				code:   "bank_account_not_found",
			},
			{
				name: "state conflict on close",
				setup: func(env *customerTestEnv) {
					env.service.closeBankAccountErr = customer.ErrBankAccountStateConflict
				},
				method: http.MethodPost,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts/" + accountID.String() + "/close",
				status: http.StatusConflict,
				code:   "bank_account_state_conflict",
			},
			{
				name: "invalid bank account transition on close",
				setup: func(env *customerTestEnv) {
					env.service.closeBankAccountErr = customer.ErrInvalidBankAccountTransition
				},
				method: http.MethodPost,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts/" + accountID.String() + "/close",
				status: http.StatusUnprocessableEntity,
				code:   "invalid_transition",
			},
			{
				name: "archived customer on create",
				setup: func(env *customerTestEnv) {
					env.service.createBankAccountErr = customer.ErrArchived
				},
				method: http.MethodPost,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts",
				status: http.StatusConflict,
				code:   "archived",
			},
			{
				name: "archived customer on close",
				setup: func(env *customerTestEnv) {
					env.service.closeBankAccountErr = customer.ErrArchived
				},
				method: http.MethodPost,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts/" + accountID.String() + "/close",
				status: http.StatusConflict,
				code:   "archived",
			},
			{
				name: "update conflict",
				setup: func(env *customerTestEnv) {
					env.service.updateBankAccountErr = customer.ErrBankAccountUpdateConflict
				},
				method: http.MethodPatch,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts/" + accountID.String(),
				status: http.StatusConflict,
				code:   "conflict",
			},
			{
				name: "archived customer on update",
				setup: func(env *customerTestEnv) {
					env.service.updateBankAccountErr = customer.ErrArchived
				},
				method: http.MethodPatch,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts/" + accountID.String(),
				status: http.StatusConflict,
				code:   "archived",
			},
			{
				name: "update closed account",
				setup: func(env *customerTestEnv) {
					env.service.updateBankAccountErr = customer.ErrInvalidBankAccountState
				},
				method: http.MethodPatch,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts/" + accountID.String(),
				status: http.StatusUnprocessableEntity,
				code:   "invalid_bank_account_state",
			},
			{
				name: "update invalid bank account",
				setup: func(env *customerTestEnv) {
					env.service.updateBankAccountErr = customer.ErrInvalidBankAccount
				},
				method: http.MethodPatch,
				path:   "/api/office/customers/" + customerID.String() + "/bank-accounts/" + accountID.String(),
				status: http.StatusUnprocessableEntity,
				code:   "invalid_bank_account",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newCustomerTestEnv(t)
				tc.setup(env)
				body := ""
				if tc.method == http.MethodPost && strings.HasSuffix(tc.path, "/bank-accounts") {
					body = `{"bank_name":"Test Bank","account_number":"1234567890","currency_code":"USD"}`
				}
				if tc.method == http.MethodPatch {
					body = `{"label":"Updated"}`
				}
				rec := env.do(t, tc.method, tc.path, body, true, true)

				assert.Equal(t, tc.status, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
			})
		}
	})

	t.Run("invalid ids and json", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		rec := env.do(t, http.MethodGet, "/api/office/customers/bad/bank-accounts", "", true, false)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(t, http.MethodPost, "/api/office/customers/"+uuid.New().String()+"/bank-accounts", `not-json`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(t, http.MethodPost, "/api/office/customers/"+uuid.New().String()+"/bank-accounts/bad/close", "", true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		customerID := uuid.New()
		accountID := uuid.New()
		rec = env.do(t, http.MethodPatch, "/api/office/customers/"+customerID.String()+"/bank-accounts/"+accountID.String(), `not-json`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(t, http.MethodPatch, "/api/office/customers/bad/bank-accounts/"+accountID.String(), `{"label":"Updated"}`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(t, http.MethodPatch, "/api/office/customers/"+customerID.String()+"/bank-accounts/bad", `{"label":"Updated"}`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		invalidExpected := []string{
			`{"expected_updated_at":""}`,
			`{"expected_updated_at":"bad"}`,
			`{"expected_updated_at":"0001-01-01T00:00:00Z"}`,
			`{"label":123}`,
		}
		for _, body := range invalidExpected {
			rec = env.do(t, http.MethodPatch, "/api/office/customers/"+customerID.String()+"/bank-accounts/"+accountID.String(), body, true, true)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())
		}

		assert.Equal(t, 0, env.service.listBankAccountsCalls)
		assert.Equal(t, 0, env.service.createBankAccountCalls)
		assert.Equal(t, 0, env.service.updateBankAccountCalls)
		assert.Equal(t, 0, env.service.closeBankAccountCalls)
	})

	t.Run("requires csrf", func(t *testing.T) {
		t.Parallel()

		env := newCustomerTestEnv(t)
		customerID := uuid.New()
		accountID := uuid.New()

		rec := env.do(t, http.MethodPost, "/api/office/customers/"+customerID.String()+"/bank-accounts", `{"bank_name":"Test Bank","account_number":"1234567890","currency_code":"USD"}`, true, false)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_csrf"}`, rec.Body.String())

		rec = env.do(t, http.MethodPost, "/api/office/customers/"+customerID.String()+"/bank-accounts/"+accountID.String()+"/close", "", true, false)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_csrf"}`, rec.Body.String())

		rec = env.do(t, http.MethodPatch, "/api/office/customers/"+customerID.String()+"/bank-accounts/"+accountID.String(), `{"label":"Updated"}`, true, false)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_csrf"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.createBankAccountCalls)
		assert.Equal(t, 0, env.service.updateBankAccountCalls)
		assert.Equal(t, 0, env.service.closeBankAccountCalls)
	})
}

type wrappedError struct {
	outer error
	inner error
}

func (e *wrappedError) Error() string {
	return e.outer.Error() + ": " + e.inner.Error()
}

func (e *wrappedError) Unwrap() []error {
	return []error{e.outer, e.inner}
}
