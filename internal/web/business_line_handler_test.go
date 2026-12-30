package web_test

import (
	"context"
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

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type fakeBusinessLineService struct {
	listCalls     int
	listCompanyID uuid.UUID
	listLines     []company.BusinessLine
	listErr       error

	createCalls     int
	createActor     audit.Actor
	createCompanyID uuid.UUID
	createName      string
	createRes       *company.BusinessLine
	createErr       error

	updateCalls     int
	updateActor     audit.Actor
	updateCompanyID uuid.UUID
	updateID        uuid.UUID
	updateName      string
	updateExpected  *time.Time
	updateRes       *company.BusinessLine
	updateErr       error

	transitionCalls     int
	transitionActor     audit.Actor
	transitionCompanyID uuid.UUID
	transitionID        uuid.UUID
	transitionNext      company.BusinessLineState
	transitionRes       *company.BusinessLine
	transitionErr       error
}

func (s *fakeBusinessLineService) ListBusinessLines(_ context.Context, companyID uuid.UUID) ([]company.BusinessLine, error) {
	s.listCalls++
	s.listCompanyID = companyID
	if s.listErr != nil {
		return nil, s.listErr
	}

	return s.listLines, nil
}

func (s *fakeBusinessLineService) CreateBusinessLine(_ context.Context, actor audit.Actor, companyID uuid.UUID, name string) (*company.BusinessLine, error) {
	s.createCalls++
	s.createActor = actor
	s.createCompanyID = companyID
	s.createName = name
	if s.createErr != nil {
		return nil, s.createErr
	}

	return s.createRes, nil
}

func (s *fakeBusinessLineService) UpdateBusinessLineName(_ context.Context, actor audit.Actor, companyID, id uuid.UUID, name string, expectedUpdatedAt *time.Time) (*company.BusinessLine, error) {
	s.updateCalls++
	s.updateActor = actor
	s.updateCompanyID = companyID
	s.updateID = id
	s.updateName = name
	s.updateExpected = expectedUpdatedAt
	if s.updateErr != nil {
		return nil, s.updateErr
	}

	return s.updateRes, nil
}

func (s *fakeBusinessLineService) TransitionBusinessLineState(_ context.Context, actor audit.Actor, companyID, id uuid.UUID, next company.BusinessLineState) (*company.BusinessLine, error) {
	s.transitionCalls++
	s.transitionActor = actor
	s.transitionCompanyID = companyID
	s.transitionID = id
	s.transitionNext = next
	if s.transitionErr != nil {
		return nil, s.transitionErr
	}

	return s.transitionRes, nil
}

type businessLineTestEnv struct {
	engine  *gin.Engine
	service *fakeBusinessLineService
	tenant  *company.Company
	current *session.Session
	codec   *csrf.Codec
}

func newBusinessLineTestEnv(t *testing.T) *businessLineTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	current := &session.Session{ID: uuid.New(), UserID: uuid.New(), CompanyID: tenant.ID, ExpiresAt: time.Now().Add(time.Hour)}
	service := &fakeBusinessLineService{}
	codec, err := csrf.New([][]byte{[]byte("0123456789abcdef0123456789abcdef")}, time.Hour, nil)
	require.NoError(t, err)

	handler, err := web.NewBusinessLineHandler(service)
	require.NoError(t, err)

	engine := gin.New()
	api := engine.Group("/api/office")
	api.Use(web.TenantMiddleware(&fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}, testProblemWriter()))
	require.NoError(t, handler.RegisterRoutes(
		api,
		web.NewSessionMiddleware(&fakeAuthenticator{current: current}, true),
		web.NewCSRFMiddleware(codec, true),
	))

	return &businessLineTestEnv{
		engine:  engine,
		service: service,
		tenant:  tenant,
		current: current,
		codec:   codec,
	}
}

func (e *businessLineTestEnv) do(method, path, body string, authenticated, withCSRF bool) *httptest.ResponseRecorder {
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
		if err != nil {
			panic(err)
		}
		req.Header.Set("X-CSRF-Token", token)
		req.AddCookie(&http.Cookie{Name: "__Host-csrf", Value: token})
	}

	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func TestBusinessLineHandlerList(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

	t.Run("returns tenant lines", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		line := company.BusinessLine{
			ID:        uuid.New(),
			CompanyID: env.tenant.ID,
			Name:      "Main business",
			State:     company.BusinessLineStateActive,
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		}
		env.service.listLines = []company.BusinessLine{line}

		rec := env.do(http.MethodGet, "/api/office/business-lines", "", true, false)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.listCalls)
		assert.Equal(t, env.tenant.ID, env.service.listCompanyID)
		assert.JSONEq(t, `{"business_lines":[{
			"id":"`+line.ID.String()+`",
			"name":"Main business",
			"state":"active",
			"created_at":"2026-12-24T10:00:00Z",
			"updated_at":"2026-12-25T10:00:00Z"
		}]}`, rec.Body.String())
	})

	t.Run("empty list", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		rec := env.do(http.MethodGet, "/api/office/business-lines", "", true, false)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"business_lines":[]}`, rec.Body.String())
	})

	t.Run("requires session", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		rec := env.do(http.MethodGet, "/api/office/business-lines", "", false, false)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, 0, env.service.listCalls)
	})

	t.Run("service error", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		env.service.listErr = errors.New("db down")
		rec := env.do(http.MethodGet, "/api/office/business-lines", "", true, false)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"internal_error"}`, rec.Body.String())
	})

	t.Run("missing tenant", func(t *testing.T) {
		t.Parallel()

		gin.SetMode(gin.TestMode)
		service := &fakeBusinessLineService{}
		codec, err := csrf.New([][]byte{[]byte("0123456789abcdef0123456789abcdef")}, time.Hour, nil)
		require.NoError(t, err)
		handler, err := web.NewBusinessLineHandler(service)
		require.NoError(t, err)
		auth := &fakeAuthenticator{current: &session.Session{ID: uuid.New(), UserID: uuid.New()}}
		engine := gin.New()
		require.NoError(t, handler.RegisterRoutes(
			engine.Group("/api/office"),
			web.NewSessionMiddleware(auth, true),
			web.NewCSRFMiddleware(codec, true),
		))

		req := httptest.NewRequest(http.MethodGet, "http://acme.main-domain.com/api/office/business-lines", nil)
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "session-token"})
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"internal_error"}`, rec.Body.String())
		assert.Equal(t, 0, service.listCalls)
	})
}

func TestBusinessLineHandlerCreate(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	t.Run("creates a business line", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		line := &company.BusinessLine{
			ID:        uuid.New(),
			CompanyID: env.tenant.ID,
			Name:      "Retail",
			State:     company.BusinessLineStateActive,
			CreatedAt: createdAt,
			UpdatedAt: createdAt,
		}
		env.service.createRes = line

		rec := env.do(http.MethodPost, "/api/office/business-lines", `{"name":" Retail "}`, true, true)

		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, 1, env.service.createCalls)
		assert.Equal(t, audit.UserActor(env.current.UserID), env.service.createActor)
		assert.Equal(t, env.tenant.ID, env.service.createCompanyID)
		assert.Equal(t, " Retail ", env.service.createName)
		assert.JSONEq(t, `{"business_line":{
			"id":"`+line.ID.String()+`",
			"name":"Retail",
			"state":"active",
			"created_at":"2026-12-24T10:00:00Z",
			"updated_at":"2026-12-24T10:00:00Z"
		}}`, rec.Body.String())
	})

	t.Run("requires CSRF", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		rec := env.do(http.MethodPost, "/api/office/business-lines", `{"name":"Retail"}`, true, false)

		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_csrf"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("rejects malformed JSON", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		rec := env.do(http.MethodPost, "/api/office/business-lines", `{"name":`, true, true)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("maps domain errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{name: "invalid name", err: company.ErrInvalidBusinessLineName, status: http.StatusUnprocessableEntity, code: "invalid_name"},
			{name: "name taken", err: company.ErrBusinessLineNameTaken, status: http.StatusConflict, code: "business_line_name_taken"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newBusinessLineTestEnv(t)
				env.service.createErr = tc.err
				rec := env.do(http.MethodPost, "/api/office/business-lines", `{"name":"Retail"}`, true, true)

				assert.Equal(t, tc.status, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
			})
		}
	})
}

func TestBusinessLineHandlerUpdate(t *testing.T) {
	t.Parallel()

	lineID := uuid.New()
	createdAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

	t.Run("renames a business line", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		updated := &company.BusinessLine{
			ID:        lineID,
			CompanyID: env.tenant.ID,
			Name:      "Wholesale",
			State:     company.BusinessLineStateActive,
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		}
		env.service.updateRes = updated

		rec := env.do(
			http.MethodPatch,
			"/api/office/business-lines/"+lineID.String(),
			`{"name":"Wholesale","expected_updated_at":"2026-12-24T10:00:00Z"}`,
			true,
			true,
		)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.updateCalls)
		assert.Equal(t, audit.UserActor(env.current.UserID), env.service.updateActor)
		assert.Equal(t, env.tenant.ID, env.service.updateCompanyID)
		assert.Equal(t, lineID, env.service.updateID)
		assert.Equal(t, "Wholesale", env.service.updateName)
		require.NotNil(t, env.service.updateExpected)
		assert.True(t, env.service.updateExpected.Equal(createdAt))
		assert.JSONEq(t, `{"business_line":{
			"id":"`+lineID.String()+`",
			"name":"Wholesale",
			"state":"active",
			"created_at":"2026-12-24T10:00:00Z",
			"updated_at":"2026-12-25T10:00:00Z"
		}}`, rec.Body.String())
	})

	t.Run("rejects invalid request", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)

		rec := env.do(http.MethodPatch, "/api/office/business-lines/bad", `{"name":"Wholesale"}`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(http.MethodPatch, "/api/office/business-lines/"+lineID.String(), `not-json`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec = env.do(
			http.MethodPatch,
			"/api/office/business-lines/"+lineID.String(),
			`{"name":"Wholesale","expected_updated_at":"yesterday"}`,
			true,
			true,
		)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, 0, env.service.updateCalls)
	})

	t.Run("maps domain errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{name: "not found", err: company.ErrBusinessLineNotFound, status: http.StatusNotFound, code: "not_found"},
			{name: "name taken", err: company.ErrBusinessLineNameTaken, status: http.StatusConflict, code: "business_line_name_taken"},
			{name: "conflict", err: company.ErrBusinessLineUpdateConflict, status: http.StatusConflict, code: "conflict"},
			{name: "invalid name", err: company.ErrInvalidBusinessLineName, status: http.StatusUnprocessableEntity, code: "invalid_name"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newBusinessLineTestEnv(t)
				env.service.updateErr = tc.err
				rec := env.do(http.MethodPatch, "/api/office/business-lines/"+lineID.String(), `{"name":"Wholesale"}`, true, true)

				assert.Equal(t, tc.status, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
			})
		}
	})
}

func TestBusinessLineHandlerUpdateState(t *testing.T) {
	t.Parallel()

	lineID := uuid.New()
	createdAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

	t.Run("transitions a business line", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		env.service.transitionRes = &company.BusinessLine{
			ID:        lineID,
			CompanyID: env.tenant.ID,
			Name:      "Retail",
			State:     company.BusinessLineStateArchived,
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		}

		rec := env.do(
			http.MethodPatch,
			"/api/office/business-lines/"+lineID.String()+"/state",
			`{"state":"archived"}`,
			true,
			true,
		)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.transitionCalls)
		assert.Equal(t, audit.UserActor(env.current.UserID), env.service.transitionActor)
		assert.Equal(t, env.tenant.ID, env.service.transitionCompanyID)
		assert.Equal(t, lineID, env.service.transitionID)
		assert.Equal(t, company.BusinessLineStateArchived, env.service.transitionNext)
		assert.JSONEq(t, `{"business_line":{
			"id":"`+lineID.String()+`",
			"name":"Retail",
			"state":"archived",
			"created_at":"2026-12-24T10:00:00Z",
			"updated_at":"2026-12-25T10:00:00Z"
		}}`, rec.Body.String())
	})

	t.Run("rejects invalid request", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)

		rec := env.do(http.MethodPatch, "/api/office/business-lines/bad/state", `{"state":"archived"}`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(http.MethodPatch, "/api/office/business-lines/"+lineID.String()+"/state", `not-json`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, 0, env.service.transitionCalls)
	})

	t.Run("maps domain errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{name: "not found", err: company.ErrBusinessLineNotFound, status: http.StatusNotFound, code: "not_found"},
			{name: "invalid state", err: company.ErrInvalidBusinessLineState, status: http.StatusUnprocessableEntity, code: "invalid_state"},
			{name: "invalid transition", err: company.ErrInvalidBusinessLineTransition, status: http.StatusUnprocessableEntity, code: "invalid_transition"},
			{name: "state conflict", err: company.ErrBusinessLineStateConflict, status: http.StatusConflict, code: "state_conflict"},
			{name: "name taken", err: company.ErrBusinessLineNameTaken, status: http.StatusConflict, code: "business_line_name_taken"},
			{name: "last active", err: company.ErrLastActiveBusinessLine, status: http.StatusConflict, code: "last_active_business_line"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newBusinessLineTestEnv(t)
				env.service.transitionErr = tc.err
				rec := env.do(
					http.MethodPatch,
					"/api/office/business-lines/"+lineID.String()+"/state",
					`{"state":"archived"}`,
					true,
					true,
				)

				assert.Equal(t, tc.status, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
			})
		}
	})
}
