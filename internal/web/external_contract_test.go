package web_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/PlatformSale/platform_sale/api/openapi"
	"github.com/PlatformSale/platform_sale/internal/apikey"
	"github.com/PlatformSale/platform_sale/internal/customer"
	"github.com/PlatformSale/platform_sale/internal/web"
)

func loadExternalContract(t *testing.T) *openapi3.T {
	t.Helper()

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	doc, err := loader.LoadFromData(openapi.V1SpecYAML())
	require.NoError(t, err)
	require.NoError(t, doc.Validate(t.Context()))

	return doc
}

func contractOperation(t *testing.T, doc *openapi3.T, path, method string) *openapi3.Operation {
	t.Helper()

	pathItem := doc.Paths.Find(path)
	require.NotNil(t, pathItem)

	var op *openapi3.Operation
	switch method {
	case http.MethodGet:
		op = pathItem.Get
	case http.MethodPost:
		op = pathItem.Post
	case http.MethodPatch:
		op = pathItem.Patch
	default:
		t.Fatalf("unsupported method %s", method)
	}
	require.NotNil(t, op, "method %s is missing for path %s", method, path)

	return op
}

func validateContractResponse(t *testing.T, doc *openapi3.T, path, method string, status int, contentType string, body []byte) error {
	t.Helper()

	op := contractOperation(t, doc, path, method)

	responseRef := op.Responses.Status(status)
	require.NotNil(t, responseRef, "status %d is missing in the contract", status)
	require.NotNil(t, responseRef.Value)
	mediaType := responseRef.Value.Content.Get(contentType)
	require.NotNil(t, mediaType, "content type %s is missing for status %d", contentType, status)
	require.NotNil(t, mediaType.Schema)

	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return err
	}

	return mediaType.Schema.Value.VisitJSON(decoded, openapi3.EnableFormatValidation())
}

func validateContractRequestBody(t *testing.T, doc *openapi3.T, path, method, contentType string, body []byte) error {
	t.Helper()

	op := contractOperation(t, doc, path, method)
	require.NotNil(t, op.RequestBody)
	require.NotNil(t, op.RequestBody.Value)
	mediaType := op.RequestBody.Value.Content.Get(contentType)
	require.NotNil(t, mediaType, "content type %s is missing for the request body", contentType)
	require.NotNil(t, mediaType.Schema)

	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return err
	}

	return mediaType.Schema.Value.VisitJSON(decoded, openapi3.EnableFormatValidation())
}

func TestExternalAPIContract(t *testing.T) {
	t.Parallel()

	doc := loadExternalContract(t)
	assert.Equal(t, "3.0.3", doc.OpenAPI)

	validKeyAuth := "Bearer ps_live_0123456789abcdef_secret"

	type recordedCase struct {
		name        string
		setup       func(t *testing.T) *externalCustomerTestEnv
		path        string
		auth        string
		status      int
		contentType string
	}

	cases := []recordedCase{
		{
			name: "200 company",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
				existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
				env.service.customers[existing.ID] = existing
				return env
			},
			auth:        validKeyAuth,
			status:      http.StatusOK,
			contentType: "application/json",
		},
		{
			name: "200 individual",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
				existing := externalSampleIndividualCustomer(env.tenant.ID, uuid.New())
				env.service.customers[existing.ID] = existing
				return env
			},
			auth:        validKeyAuth,
			status:      http.StatusOK,
			contentType: "application/json",
		},
		{
			name: "400",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
			},
			path:        "/api/external/v1/customers/not-a-uuid",
			auth:        validKeyAuth,
			status:      http.StatusBadRequest,
			contentType: "application/problem+json",
		},
		{
			name: "401",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
			},
			auth:        "",
			status:      http.StatusUnauthorized,
			contentType: "application/problem+json",
		},
		{
			name: "403",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersWrite}})
			},
			auth:        validKeyAuth,
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
		},
		{
			name: "404",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
			},
			auth:        validKeyAuth,
			status:      http.StatusNotFound,
			contentType: "application/problem+json",
		},
		{
			name: "500",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
				env.service.err = errors.New("db down")
				return env
			},
			auth:        validKeyAuth,
			status:      http.StatusInternalServerError,
			contentType: "application/problem+json",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := tc.setup(t)
			path := tc.path
			if path == "" {
				for id := range env.service.customers {
					path = "/api/external/v1/customers/" + id.String()
					break
				}
			}
			if path == "" {
				path = "/api/external/v1/customers/" + uuid.New().String()
			}

			rec := env.do(t, path, tc.auth, "")

			require.Equal(t, tc.status, rec.Code)
			assert.Contains(t, rec.Header().Get("Content-Type"), tc.contentType)
			require.NoError(t, validateContractResponse(t, doc, "/customers/{id}", http.MethodGet, tc.status, tc.contentType, rec.Body.Bytes()))
		})
	}

	t.Run("additional properties are rejected", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), validKeyAuth, "")
		require.Equal(t, http.StatusOK, rec.Code)

		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		raw["unexpected"] = true
		body, err := json.Marshal(raw)
		require.NoError(t, err)

		require.Error(t, validateContractResponse(t, doc, "/customers/{id}", http.MethodGet, http.StatusOK, "application/json", body))

		problemRec := env.do(t, "/api/external/v1/customers/"+uuid.New().String(), validKeyAuth, "")
		require.Equal(t, http.StatusNotFound, problemRec.Code)
		var problem map[string]any
		require.NoError(t, json.Unmarshal(problemRec.Body.Bytes(), &problem))
		problem["unexpected"] = true
		problemBody, err := json.Marshal(problem)
		require.NoError(t, err)

		require.Error(t, validateContractResponse(t, doc, "/customers/{id}", http.MethodGet, http.StatusNotFound, "application/problem+json", problemBody))
	})
}

func TestExternalAPICreateContract(t *testing.T) {
	t.Parallel()

	doc := loadExternalContract(t)

	validKeyAuth := "Bearer ps_live_0123456789abcdef_secret"
	const postPath = "/api/external/v1/customers"

	type recordedCase struct {
		name        string
		setup       func(t *testing.T) *externalCustomerTestEnv
		body        string
		auth        string
		status      int
		contentType string
		checkBody   bool
	}

	companyBody := func(t *testing.T) string {
		return `{
			"business_line_id":"` + uuid.New().String() + `",
			"kind":"company",
			"name":"Acme LLC",
			"email":"billing@acme.test",
			"tax_id":"7701234567",
			"company":{"legal_name":"Acme LLC","legal_name_short":"Acme","registration_number":"1234567890","country_code":"US"}
		}`
	}
	individualBody := func(t *testing.T) string {
		return `{
			"business_line_id":"` + uuid.New().String() + `",
			"kind":"individual",
			"name":"Jane Doe",
			"email":"jane@acme.test",
			"individual":{"first_name":"Jane","last_name":"Doe","middle_name":"A","birth_date":"1990-01-31"}
		}`
	}

	writeEnv := func(t *testing.T) *externalCustomerTestEnv {
		return newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
	}

	cases := []recordedCase{
		{
			name: "201 company",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return writeEnv(t)
			},
			body:        companyBody(t),
			auth:        validKeyAuth,
			status:      http.StatusCreated,
			contentType: "application/json",
			checkBody:   true,
		},
		{
			name: "201 individual",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return writeEnv(t)
			},
			body:        individualBody(t),
			auth:        validKeyAuth,
			status:      http.StatusCreated,
			contentType: "application/json",
			checkBody:   true,
		},
		{
			name: "201 company with unknown fields",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return writeEnv(t)
			},
			body: `{
				"business_line_id":"` + uuid.New().String() + `",
				"kind":"company",
				"unknown":"ignored",
				"company":{"legal_name":"Acme LLC","unknown_detail":"ignored"},
				"individual":{"first_name":"Ignored","last_name":"Ignored"}
			}`,
			auth:        validKeyAuth,
			status:      http.StatusCreated,
			contentType: "application/json",
			checkBody:   true,
		},
		{
			name: "400",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return writeEnv(t)
			},
			body:        `{"business_line_id":"bad","kind":"company","company":{"legal_name":"Acme LLC"}}`,
			auth:        validKeyAuth,
			status:      http.StatusBadRequest,
			contentType: "application/problem+json",
		},
		{
			name: "401",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return writeEnv(t)
			},
			body:        companyBody(t),
			auth:        "",
			status:      http.StatusUnauthorized,
			contentType: "application/problem+json",
		},
		{
			name: "403",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
			},
			body:        companyBody(t),
			auth:        validKeyAuth,
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
		},
		{
			name: "409",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				env := writeEnv(t)
				env.service.createErr = customer.ErrEmailTaken
				return env
			},
			body:        companyBody(t),
			auth:        validKeyAuth,
			status:      http.StatusConflict,
			contentType: "application/problem+json",
		},
		{
			name: "422",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				env := writeEnv(t)
				env.service.createErr = customer.ErrInvalidName
				return env
			},
			body:        companyBody(t),
			auth:        validKeyAuth,
			status:      http.StatusUnprocessableEntity,
			contentType: "application/problem+json",
		},
		{
			name: "500",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				env := writeEnv(t)
				env.service.createErr = errors.New("db down")
				return env
			},
			body:        companyBody(t),
			auth:        validKeyAuth,
			status:      http.StatusInternalServerError,
			contentType: "application/problem+json",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := tc.setup(t)
			rec := env.doPost(t, postPath, tc.auth, tc.body)

			require.Equal(t, tc.status, rec.Code)
			assert.Contains(t, rec.Header().Get("Content-Type"), tc.contentType)
			require.NoError(t, validateContractResponse(t, doc, "/customers", http.MethodPost, tc.status, tc.contentType, rec.Body.Bytes()))

			if tc.checkBody {
				require.NoError(t, validateContractRequestBody(t, doc, "/customers", http.MethodPost, "application/json", []byte(tc.body)))
			}
		})
	}
}

func TestExternalAPIUpdateContract(t *testing.T) {
	t.Parallel()

	doc := loadExternalContract(t)

	validKeyAuth := "Bearer ps_live_0123456789abcdef_secret"

	type recordedCase struct {
		name        string
		setup       func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID)
		body        string
		auth        string
		status      int
		contentType string
		checkBody   bool
	}

	writeEnv := func(t *testing.T) *externalCustomerTestEnv {
		return newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}})
	}
	companyEnv := func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
		env := writeEnv(t)
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing
		return env, existing.ID
	}
	individualEnv := func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
		env := writeEnv(t)
		existing := externalSampleActiveIndividualCustomer(env.tenant.ID, uuid.New())
		env.service.customers[existing.ID] = existing
		return env, existing.ID
	}

	cases := []recordedCase{
		{
			name: "200 company",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env, id := companyEnv(t)
				return env, id
			},
			body:        `{"email":"new@acme.test","expected_updated_at":"2026-12-28T12:00:00Z","company":{"legal_name_short":"Acme","country_code":null}}`,
			auth:        validKeyAuth,
			status:      http.StatusOK,
			contentType: "application/json",
			checkBody:   true,
		},
		{
			name: "200 individual",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env, id := individualEnv(t)
				return env, id
			},
			body:        `{"name":"","individual":{"first_name":"Janet","last_name":"Doe","middle_name":null,"birth_date":null}}`,
			auth:        validKeyAuth,
			status:      http.StatusOK,
			contentType: "application/json",
			checkBody:   true,
		},
		{
			name: "200 company with unknown fields",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env, id := companyEnv(t)
				return env, id
			},
			body:        `{"unknown":"ignored","email":"new@acme.test","company":{"legal_name":"Acme LLC","unknown_detail":"ignored"}}`,
			auth:        validKeyAuth,
			status:      http.StatusOK,
			contentType: "application/json",
			checkBody:   true,
		},
		{
			name: "400",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env, _ := companyEnv(t)
				return env, uuid.Nil
			},
			body:        `{"expected_updated_at":"not-a-timestamp"}`,
			auth:        validKeyAuth,
			status:      http.StatusBadRequest,
			contentType: "application/problem+json",
		},
		{
			name: "401",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env, id := companyEnv(t)
				return env, id
			},
			body:        `{"email":"new@acme.test"}`,
			auth:        "",
			status:      http.StatusUnauthorized,
			contentType: "application/problem+json",
		},
		{
			name: "403",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env := newExternalCustomerTestEnv(t, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
				existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
				env.service.customers[existing.ID] = existing
				return env, existing.ID
			},
			body:        `{"email":"new@acme.test"}`,
			auth:        validKeyAuth,
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
		},
		{
			name: "404",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env := writeEnv(t)
				return env, uuid.New()
			},
			body:        `{"email":"new@acme.test"}`,
			auth:        validKeyAuth,
			status:      http.StatusNotFound,
			contentType: "application/problem+json",
		},
		{
			name: "409",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env, id := companyEnv(t)
				env.service.updateErr = customer.ErrArchived
				return env, id
			},
			body:        `{"email":"new@acme.test"}`,
			auth:        validKeyAuth,
			status:      http.StatusConflict,
			contentType: "application/problem+json",
		},
		{
			name: "422",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env, id := companyEnv(t)
				env.service.updateErr = customer.ErrInvalidName
				return env, id
			},
			body:        `{"name":" "}`,
			auth:        validKeyAuth,
			status:      http.StatusUnprocessableEntity,
			contentType: "application/problem+json",
		},
		{
			name: "500",
			setup: func(t *testing.T) (*externalCustomerTestEnv, uuid.UUID) {
				env, id := companyEnv(t)
				env.service.updateErr = errors.New("db down")
				return env, id
			},
			body:        `{"email":"new@acme.test"}`,
			auth:        validKeyAuth,
			status:      http.StatusInternalServerError,
			contentType: "application/problem+json",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env, id := tc.setup(t)
			if id == uuid.Nil {
				id = uuid.New()
			}
			path := "/api/external/v1/customers/" + id.String()
			rec := env.doPatch(t, path, tc.auth, tc.body)

			require.Equal(t, tc.status, rec.Code)
			assert.Contains(t, rec.Header().Get("Content-Type"), tc.contentType)
			require.NoError(t, validateContractResponse(t, doc, "/customers/{id}", http.MethodPatch, tc.status, tc.contentType, rec.Body.Bytes()))

			if tc.checkBody {
				require.NoError(t, validateContractRequestBody(t, doc, "/customers/{id}", http.MethodPatch, "application/json", []byte(tc.body)))
			}
		})
	}
}

func TestOpenAPISpecYAMLAndJSONAreEquivalent(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	handler, err := web.NewOpenAPIDocsHandler(openapi.V1SpecYAML())
	require.NoError(t, err)
	engine := gin.New()
	require.NoError(t, handler.RegisterRoutes(engine, false))

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.com/openapi/v1/openapi.json", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var fromYAML any
	require.NoError(t, yaml.Unmarshal(openapi.V1SpecYAML(), &fromYAML))
	yamlJSON, err := json.Marshal(fromYAML)
	require.NoError(t, err)
	var expected any
	require.NoError(t, json.Unmarshal(yamlJSON, &expected))

	var actual any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &actual))

	assert.Equal(t, expected, actual)
}
