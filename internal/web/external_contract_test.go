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

func validateContractResponse(t *testing.T, doc *openapi3.T, status int, contentType string, body []byte) error {
	t.Helper()

	pathItem := doc.Paths.Find("/customers/{id}")
	require.NotNil(t, pathItem)
	require.NotNil(t, pathItem.Get)

	responseRef := pathItem.Get.Responses.Status(status)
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
				env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
				existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
				env.reader.customers[existing.ID] = existing
				return env
			},
			auth:        validKeyAuth,
			status:      http.StatusOK,
			contentType: "application/json",
		},
		{
			name: "200 individual",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
				existing := externalSampleIndividualCustomer(env.tenant.ID, uuid.New())
				env.reader.customers[existing.ID] = existing
				return env
			},
			auth:        validKeyAuth,
			status:      http.StatusOK,
			contentType: "application/json",
		},
		{
			name: "400",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
			},
			path:        "/api/external/v1/customers/not-a-uuid",
			auth:        validKeyAuth,
			status:      http.StatusBadRequest,
			contentType: "application/problem+json",
		},
		{
			name: "401",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
			},
			auth:        "",
			status:      http.StatusUnauthorized,
			contentType: "application/problem+json",
		},
		{
			name: "403",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersWrite}})
			},
			auth:        validKeyAuth,
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
		},
		{
			name: "404",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				return newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
			},
			auth:        validKeyAuth,
			status:      http.StatusNotFound,
			contentType: "application/problem+json",
		},
		{
			name: "500",
			setup: func(t *testing.T) *externalCustomerTestEnv {
				env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
				env.reader.err = errors.New("db down")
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
				for id := range env.reader.customers {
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
			require.NoError(t, validateContractResponse(t, doc, tc.status, tc.contentType, rec.Body.Bytes()))
		})
	}

	t.Run("additional properties are rejected", func(t *testing.T) {
		t.Parallel()

		env := newExternalCustomerTestEnv(t, apikey.ScopeCustomersRead, externalTestKeySpec{scopes: []string{apikey.ScopeCustomersRead}})
		existing := externalSampleCompanyCustomer(env.tenant.ID, uuid.New())
		env.reader.customers[existing.ID] = existing

		rec := env.do(t, "/api/external/v1/customers/"+existing.ID.String(), validKeyAuth, "")
		require.Equal(t, http.StatusOK, rec.Code)

		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		raw["unexpected"] = true
		body, err := json.Marshal(raw)
		require.NoError(t, err)

		require.Error(t, validateContractResponse(t, doc, http.StatusOK, "application/json", body))

		problemRec := env.do(t, "/api/external/v1/customers/"+uuid.New().String(), validKeyAuth, "")
		require.Equal(t, http.StatusNotFound, problemRec.Code)
		var problem map[string]any
		require.NoError(t, json.Unmarshal(problemRec.Body.Bytes(), &problem))
		problem["unexpected"] = true
		problemBody, err := json.Marshal(problem)
		require.NoError(t, err)

		require.Error(t, validateContractResponse(t, doc, http.StatusNotFound, "application/problem+json", problemBody))
	})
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
