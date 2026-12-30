package web_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type fakeAuditService struct {
	calls     int
	companyID uuid.UUID
	filter    audit.Filter
	limit     int
	offset    int
	res       audit.ListResult
	err       error
}

func (s *fakeAuditService) List(_ context.Context, companyID uuid.UUID, filter audit.Filter, limit, offset int) (audit.ListResult, error) {
	s.calls++
	s.companyID = companyID
	s.filter = filter
	s.limit = limit
	s.offset = offset
	if s.err != nil {
		return audit.ListResult{}, s.err
	}

	return s.res, nil
}

type auditTestEnv struct {
	engine  *gin.Engine
	service *fakeAuditService
	tenant  *company.Company
}

func newAuditTestEnv(t *testing.T) *auditTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	current := &session.Session{ID: uuid.New(), UserID: uuid.New(), CompanyID: tenant.ID, ExpiresAt: time.Now().Add(time.Hour)}
	service := &fakeAuditService{}

	handler, err := web.NewAuditHandler(service)
	require.NoError(t, err)

	engine := gin.New()
	api := engine.Group("/api/office")
	api.Use(web.TenantMiddleware(&fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}, testProblemWriter()))
	require.NoError(t, handler.RegisterRoutes(
		api,
		web.NewSessionMiddleware(&fakeAuthenticator{current: current}, true),
	))

	return &auditTestEnv{
		engine:  engine,
		service: service,
		tenant:  tenant,
	}
}

func (e *auditTestEnv) get(t *testing.T, path string, authenticated bool) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "http://acme.main-domain.com"+path, nil)
	req.Host = e.tenant.Domain
	if authenticated {
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "session-token"})
	}

	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func sampleLabeledEntry(actor audit.Actor, label *string, action string, changes audit.Changes, createdAt time.Time) audit.LabeledEntry {
	return audit.LabeledEntry{
		Entry: audit.Entry{
			ID:             uuid.New(),
			CompanyID:      uuid.New(),
			Actor:          actor,
			RootEntityType: "customer",
			RootEntityID:   uuid.New(),
			EntityType:     "customer",
			EntityID:       uuid.New(),
			Action:         action,
			Changes:        changes,
			CreatedAt:      createdAt,
		},
		ActorLabel: label,
	}
}

func TestAuditHandlerList(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	userID := uuid.New()
	label := "user@example.com"

	t.Run("requires session", func(t *testing.T) {
		t.Parallel()

		env := newAuditTestEnv(t)
		rec := env.get(t, "/api/office/audit", false)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, 0, env.service.calls)
	})

	t.Run("defaults and response shape", func(t *testing.T) {
		t.Parallel()

		env := newAuditTestEnv(t)
		userEntry := sampleLabeledEntry(audit.UserActor(userID), &label, "customer.created", audit.Changes(`{"name":[null,"Acme"]}`), now)
		systemEntry := sampleLabeledEntry(audit.SystemActor(), nil, "customer.archived", nil, now.Add(-time.Hour))
		env.service.res = audit.ListResult{Entries: []audit.LabeledEntry{userEntry, systemEntry}, Total: 2}

		rec := env.get(t, "/api/office/audit", true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.calls)
		assert.Equal(t, env.tenant.ID, env.service.companyID)
		assert.Nil(t, env.service.filter.Root)
		assert.Nil(t, env.service.filter.Entity)
		assert.Equal(t, 20, env.service.limit)
		assert.Equal(t, 0, env.service.offset)

		assert.JSONEq(t, `{
			"entries": [
				{
					"id": "`+userEntry.ID.String()+`",
					"actor_type": "user",
					"actor_id": "`+userID.String()+`",
					"actor_label": "user@example.com",
					"root_entity_type": "customer",
					"root_entity_id": "`+userEntry.RootEntityID.String()+`",
					"entity_type": "customer",
					"entity_id": "`+userEntry.EntityID.String()+`",
					"action": "customer.created",
					"changes": {"name": [null, "Acme"]},
					"created_at": "2026-12-28T12:00:00Z"
				},
				{
					"id": "`+systemEntry.ID.String()+`",
					"actor_type": "system",
					"actor_id": null,
					"root_entity_type": "customer",
					"root_entity_id": "`+systemEntry.RootEntityID.String()+`",
					"entity_type": "customer",
					"entity_id": "`+systemEntry.EntityID.String()+`",
					"action": "customer.archived",
					"changes": {},
					"created_at": "2026-12-28T11:00:00Z"
				}
			],
			"total": 2,
			"limit": 20,
			"offset": 0
		}`, rec.Body.String())
	})

	t.Run("custom pagination and filters", func(t *testing.T) {
		t.Parallel()

		env := newAuditTestEnv(t)
		rootID := uuid.New()
		entityID := uuid.New()
		path := "/api/office/audit?root_entity_type=customer&root_entity_id=" + rootID.String() +
			"&entity_type=bank_account&entity_id=" + entityID.String() + "&limit=5&offset=10"

		rec := env.get(t, path, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.calls)
		assert.Equal(t, env.tenant.ID, env.service.companyID)
		require.NotNil(t, env.service.filter.Root)
		assert.Equal(t, "customer", env.service.filter.Root.Type)
		assert.Equal(t, rootID, env.service.filter.Root.ID)
		require.NotNil(t, env.service.filter.Entity)
		assert.Equal(t, "bank_account", env.service.filter.Entity.Type)
		assert.Equal(t, entityID, env.service.filter.Entity.ID)
		assert.Equal(t, 5, env.service.limit)
		assert.Equal(t, 10, env.service.offset)
		assert.JSONEq(t, `{"entries":[],"total":0,"limit":5,"offset":10}`, rec.Body.String())
	})

	t.Run("invalid requests", func(t *testing.T) {
		t.Parallel()

		id := uuid.New().String()
		cases := []struct {
			name string
			path string
			code string
		}{
			{name: "root type without id", path: "/api/office/audit?root_entity_type=customer", code: "invalid_request"},
			{name: "root id without type", path: "/api/office/audit?root_entity_id=" + id, code: "invalid_request"},
			{name: "entity type without id", path: "/api/office/audit?entity_type=customer", code: "invalid_request"},
			{name: "entity id without type", path: "/api/office/audit?entity_id=" + id, code: "invalid_request"},
			{name: "invalid root id", path: "/api/office/audit?root_entity_type=customer&root_entity_id=bad", code: "invalid_request"},
			{name: "nil root id", path: "/api/office/audit?root_entity_type=customer&root_entity_id=" + uuid.Nil.String(), code: "invalid_request"},
			{name: "invalid entity id", path: "/api/office/audit?entity_type=customer&entity_id=bad", code: "invalid_request"},
			{name: "nil entity id", path: "/api/office/audit?entity_type=customer&entity_id=" + uuid.Nil.String(), code: "invalid_request"},
			{name: "non-integer limit", path: "/api/office/audit?limit=x", code: "invalid_request"},
			{name: "non-integer offset", path: "/api/office/audit?offset=x", code: "invalid_request"},
			{name: "zero limit", path: "/api/office/audit?limit=0", code: "invalid_pagination"},
			{name: "limit too large", path: "/api/office/audit?limit=101", code: "invalid_pagination"},
			{name: "negative offset", path: "/api/office/audit?offset=-1", code: "invalid_pagination"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newAuditTestEnv(t)
				rec := env.get(t, tc.path, true)

				assert.Equal(t, http.StatusBadRequest, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
				assert.Equal(t, 0, env.service.calls)
			})
		}
	})

	t.Run("service error", func(t *testing.T) {
		t.Parallel()

		env := newAuditTestEnv(t)
		env.service.err = errors.New("db down")

		rec := env.get(t, "/api/office/audit", true)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"internal_error"}`, rec.Body.String())
		assert.Equal(t, 1, env.service.calls)
	})

	t.Run("requires service", func(t *testing.T) {
		t.Parallel()

		_, err := web.NewAuditHandler(nil)
		require.Error(t, err)
	})
}
