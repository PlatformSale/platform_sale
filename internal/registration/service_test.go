package registration_test

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/i18n"
	"github.com/PlatformSale/platform_sale/internal/platform/securetoken"
	"github.com/PlatformSale/platform_sale/internal/registration"
	"github.com/PlatformSale/platform_sale/internal/user"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time {
	return c.now
}

type fakeCompanyRepository struct {
	records           map[uuid.UUID]company.Company
	createErr         error
	getErr            error
	updateErr         error
	conflictActivates bool
	createCalls       int
	updateCalls       int
}

func newFakeCompanyRepository() *fakeCompanyRepository {
	return &fakeCompanyRepository{records: map[uuid.UUID]company.Company{}}
}

func (f *fakeCompanyRepository) Create(_ context.Context, c company.Company) (*company.Company, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}

	c.ID = uuid.New()
	f.records[c.ID] = c
	return &c, nil
}

func (f *fakeCompanyRepository) GetByID(_ context.Context, id uuid.UUID) (*company.Company, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}

	c, ok := f.records[id]
	if !ok {
		return nil, company.ErrNotFound
	}

	return &c, nil
}

func (f *fakeCompanyRepository) UpdateState(_ context.Context, id uuid.UUID, currentState, nextState company.State, updatedAt time.Time) (*company.Company, error) {
	f.updateCalls++
	if f.updateErr != nil {
		if errors.Is(f.updateErr, company.ErrStateConflict) && f.conflictActivates {
			if c, ok := f.records[id]; ok {
				c.State = nextState
				c.UpdatedAt = updatedAt
				f.records[id] = c
			}
		}
		return nil, f.updateErr
	}

	c, ok := f.records[id]
	if !ok {
		return nil, company.ErrNotFound
	}
	if c.State != currentState {
		return nil, company.ErrStateConflict
	}

	c.State = nextState
	c.UpdatedAt = updatedAt
	f.records[id] = c
	return &c, nil
}

type fakeUserRepository struct {
	records     map[uuid.UUID]user.User
	createErr   error
	getErr      error
	updateErr   error
	createCalls int
	updateCalls int
}

func newFakeUserRepository() *fakeUserRepository {
	return &fakeUserRepository{records: map[uuid.UUID]user.User{}}
}

func (f *fakeUserRepository) Create(_ context.Context, u user.User) (*user.User, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}

	u.ID = uuid.New()
	f.records[u.ID] = u
	return &u, nil
}

func (f *fakeUserRepository) GetByID(_ context.Context, id uuid.UUID) (*user.User, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}

	u, ok := f.records[id]
	if !ok {
		return nil, user.ErrNotFound
	}

	return &u, nil
}

func (f *fakeUserRepository) UpdateState(_ context.Context, id uuid.UUID, currentState, nextState user.State, updatedAt time.Time) (*user.User, error) {
	f.updateCalls++
	if f.updateErr != nil {
		return nil, f.updateErr
	}

	u, ok := f.records[id]
	if !ok {
		return nil, user.ErrNotFound
	}
	if u.State != currentState {
		return nil, user.ErrStateConflict
	}

	u.State = nextState
	u.UpdatedAt = updatedAt
	f.records[id] = u
	return &u, nil
}

type fakeBusinessLineRepository struct {
	records     map[uuid.UUID]company.BusinessLine
	lines       []company.BusinessLine
	createErr   error
	createCalls int
}

func newFakeBusinessLineRepository() *fakeBusinessLineRepository {
	return &fakeBusinessLineRepository{records: map[uuid.UUID]company.BusinessLine{}}
}

func (f *fakeBusinessLineRepository) CreateBusinessLine(_ context.Context, l company.BusinessLine) (*company.BusinessLine, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}

	l.ID = uuid.New()
	f.records[l.ID] = l
	f.lines = append(f.lines, l)
	return &l, nil
}

type fakeJobEnqueuer struct {
	jobs []registration.ConfirmationJob
	err  error
}

func (f *fakeJobEnqueuer) EnqueueConfirmation(_ context.Context, job registration.ConfirmationJob) error {
	if f.err != nil {
		return f.err
	}

	f.jobs = append(f.jobs, job)
	return nil
}

type fakeAuditRepository struct {
	entries     []audit.Entry
	createErr   error
	createCalls int
}

func (f *fakeAuditRepository) Create(_ context.Context, e *audit.Entry) (*audit.Entry, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}
	if e == nil {
		return nil, errors.New("audit entry is required")
	}

	copied := *e
	f.entries = append(f.entries, copied)
	return &copied, nil
}

type fakeTransactor struct {
	companies     *fakeCompanyRepository
	users         *fakeUserRepository
	businessLines *fakeBusinessLineRepository
	jobs          *fakeJobEnqueuer
	audit         *fakeAuditRepository
	calls         int
	err           error
}

func (f *fakeTransactor) WithinTx(ctx context.Context, fn func(repos registration.Repositories) error) error {
	f.calls++
	if f.err != nil {
		return f.err
	}

	repos := registration.Repositories{
		Companies: f.companies,
		Users:     f.users,
		Jobs:      f.jobs,
	}
	if f.businessLines != nil {
		repos.BusinessLines = f.businessLines
	}
	if f.audit != nil {
		repos.Audit = f.audit
	}

	return fn(repos)
}

func newTestService(t *testing.T, clock *testClock) (*registration.Service, *fakeTransactor, *securetoken.Codec) {
	t.Helper()

	tokens, err := securetoken.New([][]byte{testKey}, clock.Now)
	require.NoError(t, err)

	translations, err := i18n.New()
	require.NoError(t, err)

	transactor := &fakeTransactor{
		companies:     newFakeCompanyRepository(),
		users:         newFakeUserRepository(),
		businessLines: newFakeBusinessLineRepository(),
		jobs:          &fakeJobEnqueuer{},
		audit:         &fakeAuditRepository{},
	}

	service, err := registration.NewService(transactor, tokens, registration.Config{
		BaseDomain:   "main-domain.com",
		BaseURL:      "https://main-domain.com/",
		Now:          clock.Now,
		Translations: translations,
	})
	require.NoError(t, err)

	return service, transactor, tokens
}

func TestNewServiceRejectsInvalidConfig(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	tokens, err := securetoken.New([][]byte{testKey}, clock.Now)
	require.NoError(t, err)
	translations, err := i18n.New()
	require.NoError(t, err)
	transactor := &fakeTransactor{
		companies:     newFakeCompanyRepository(),
		users:         newFakeUserRepository(),
		businessLines: newFakeBusinessLineRepository(),
		jobs:          &fakeJobEnqueuer{},
		audit:         &fakeAuditRepository{},
	}

	_, err = registration.NewService(nil, tokens, registration.Config{BaseDomain: "main-domain.com", Translations: translations})
	require.ErrorIs(t, err, registration.ErrInvalidConfig)

	_, err = registration.NewService(transactor, nil, registration.Config{BaseDomain: "main-domain.com", Translations: translations})
	require.ErrorIs(t, err, registration.ErrInvalidConfig)

	_, err = registration.NewService(transactor, tokens, registration.Config{BaseDomain: "main-domain.com"})
	require.ErrorIs(t, err, registration.ErrInvalidConfig)

	_, err = registration.NewService(transactor, tokens, registration.Config{BaseDomain: "bad domain", Translations: translations})
	require.ErrorIs(t, err, registration.ErrInvalidConfig)

	_, err = registration.NewService(transactor, tokens, registration.Config{
		BaseDomain:   "main-domain.com",
		ConfirmTTL:   -time.Minute,
		Translations: translations,
	})
	require.ErrorIs(t, err, registration.ErrInvalidConfig)

	service, err := registration.NewService(transactor, tokens, registration.Config{
		BaseDomain:   "main-domain.com",
		Translations: translations,
	})
	require.NoError(t, err)
	assert.NotNil(t, service)
}

func TestServiceRegister(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, tokens := newTestService(t, clock)

	result, err := service.Register(context.Background(), registration.RegisterInput{
		CompanyName: "  Acme Ltd  ",
		Subdomain:   "  ACME  ",
		Email:       " Owner@Example.COM ",
	})
	require.NoError(t, err)

	assert.Equal(t, 1, transactor.calls)
	require.NotNil(t, result.Company)
	require.NotNil(t, result.User)

	assert.NotEqual(t, uuid.Nil, result.Company.ID)
	assert.Equal(t, "Acme Ltd", result.Company.Name)
	assert.Equal(t, "acme.main-domain.com", result.Company.Domain)
	assert.Equal(t, company.StatePending, result.Company.State)
	assert.Equal(t, clock.now, result.Company.CreatedAt)
	assert.Equal(t, clock.now, result.Company.UpdatedAt)

	assert.NotEqual(t, uuid.Nil, result.User.ID)
	assert.Equal(t, result.Company.ID, result.User.CompanyID)
	assert.Equal(t, "owner@example.com", result.User.Email)
	assert.Equal(t, user.StatePending, result.User.State)

	require.Len(t, transactor.businessLines.lines, 1)
	line := transactor.businessLines.lines[0]
	assert.Equal(t, result.Company.ID, line.CompanyID)
	assert.Equal(t, "Main business", line.Name)
	assert.Equal(t, company.BusinessLineStateActive, line.State)
	assert.Equal(t, clock.now, line.CreatedAt)
	assert.Equal(t, clock.now, line.UpdatedAt)

	require.Len(t, transactor.jobs.jobs, 1)
	job := transactor.jobs.jobs[0]
	assert.Equal(t, result.Company.ID, job.CompanyID)
	assert.Equal(t, result.User.ID, job.UserID)
	assert.Equal(t, "owner@example.com", job.To)
	assert.Equal(t, "Acme Ltd", job.CompanyName)

	parsed, err := url.Parse(job.ConfirmURL)
	require.NoError(t, err)
	assert.Equal(t, "https", parsed.Scheme)
	assert.Equal(t, "main-domain.com", parsed.Host)
	assert.Equal(t, "/join/confirm", parsed.Path)

	confirmToken := parsed.Query().Get("token")
	require.NotEmpty(t, confirmToken)

	claims, err := tokens.Verify(confirmToken, registration.ConfirmTokenPurpose)
	require.NoError(t, err)
	assert.Equal(t, result.Company.ID, claims.CompanyID)
	assert.Equal(t, result.User.ID, claims.UserID)
	assert.Equal(t, clock.now.Add(registration.DefaultConfirmTokenTTL), claims.ExpiresAt)

	require.Len(t, transactor.audit.entries, 3)
	assert.Equal(t, 3, transactor.audit.createCalls)
	actor := audit.UserActor(result.User.ID)

	companyEntry := transactor.audit.entries[0]
	assert.Equal(t, result.Company.ID, companyEntry.CompanyID)
	assert.Equal(t, actor, companyEntry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, companyEntry.RootEntityType)
	assert.Equal(t, result.Company.ID, companyEntry.RootEntityID)
	assert.Equal(t, audit.EntityTypeCompany, companyEntry.EntityType)
	assert.Equal(t, result.Company.ID, companyEntry.EntityID)
	assert.Equal(t, audit.ActionCompanyCreated, companyEntry.Action)
	assert.Equal(t, clock.now, companyEntry.CreatedAt)
	assert.JSONEq(t, `{"name":[null,"Acme Ltd"],"domain":[null,"acme.main-domain.com"],"state":[null,"pending"]}`, string(companyEntry.Changes))

	userEntry := transactor.audit.entries[1]
	assert.Equal(t, result.Company.ID, userEntry.CompanyID)
	assert.Equal(t, actor, userEntry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, userEntry.RootEntityType)
	assert.Equal(t, result.Company.ID, userEntry.RootEntityID)
	assert.Equal(t, audit.EntityTypeUser, userEntry.EntityType)
	assert.Equal(t, result.User.ID, userEntry.EntityID)
	assert.Equal(t, audit.ActionUserCreated, userEntry.Action)
	assert.Equal(t, clock.now, userEntry.CreatedAt)
	assert.JSONEq(t, `{"email":[null,"owner@example.com"],"state":[null,"pending"]}`, string(userEntry.Changes))

	lineEntry := transactor.audit.entries[2]
	assert.Equal(t, result.Company.ID, lineEntry.CompanyID)
	assert.Equal(t, actor, lineEntry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, lineEntry.RootEntityType)
	assert.Equal(t, result.Company.ID, lineEntry.RootEntityID)
	assert.Equal(t, audit.EntityTypeBusinessLine, lineEntry.EntityType)
	assert.Equal(t, line.ID, lineEntry.EntityID)
	assert.Equal(t, audit.ActionBusinessLineCreated, lineEntry.Action)
	assert.Equal(t, clock.now, lineEntry.CreatedAt)
	assert.JSONEq(t, `{"name":[null,"Main business"],"state":[null,"active"]}`, string(lineEntry.Changes))
}

func TestServiceRegisterValidationErrors(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}

	cases := []struct {
		name  string
		input registration.RegisterInput
		want  error
	}{
		{
			name:  "reserved subdomain",
			input: registration.RegisterInput{CompanyName: "Acme", Subdomain: "www", Email: "owner@example.com"},
			want:  company.ErrSubdomainReserved,
		},
		{
			name:  "invalid subdomain",
			input: registration.RegisterInput{CompanyName: "Acme", Subdomain: "bad.sub", Email: "owner@example.com"},
			want:  company.ErrInvalidDomain,
		},
		{
			name:  "invalid company name",
			input: registration.RegisterInput{CompanyName: "  ", Subdomain: "acme", Email: "owner@example.com"},
			want:  company.ErrInvalidName,
		},
		{
			name:  "invalid email",
			input: registration.RegisterInput{CompanyName: "Acme", Subdomain: "acme", Email: "not-an-email"},
			want:  user.ErrInvalidEmail,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			service, transactor, _ := newTestService(t, clock)
			_, err := service.Register(context.Background(), tc.input)
			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, 0, transactor.calls)
			assert.Empty(t, transactor.jobs.jobs)
		})
	}
}

func TestServiceRegisterDomainTaken(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, _ := newTestService(t, clock)
	transactor.companies.createErr = company.ErrDomainTaken

	_, err := service.Register(context.Background(), registration.RegisterInput{
		CompanyName: "Acme",
		Subdomain:   "acme",
		Email:       "owner@example.com",
	})
	require.ErrorIs(t, err, company.ErrDomainTaken)
	assert.Equal(t, 1, transactor.companies.createCalls)
	assert.Equal(t, 0, transactor.users.createCalls)
	assert.Equal(t, 0, transactor.businessLines.createCalls)
	assert.Empty(t, transactor.jobs.jobs)
}

func TestServiceRegisterBusinessLineCreateError(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, _ := newTestService(t, clock)
	createErr := errors.New("business line repo unavailable")
	transactor.businessLines.createErr = createErr

	result, err := service.Register(context.Background(), registration.RegisterInput{
		CompanyName: "Acme",
		Subdomain:   "acme",
		Email:       "owner@example.com",
	})
	require.ErrorIs(t, err, createErr)
	assert.Nil(t, result)
	assert.Equal(t, 1, transactor.companies.createCalls)
	assert.Equal(t, 1, transactor.users.createCalls)
	assert.Equal(t, 1, transactor.businessLines.createCalls)
	assert.Empty(t, transactor.jobs.jobs)
}

func TestServiceRegisterMissingBusinessLineRepository(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, _ := newTestService(t, clock)
	transactor.businessLines = nil

	result, err := service.Register(context.Background(), registration.RegisterInput{
		CompanyName: "Acme",
		Subdomain:   "acme",
		Email:       "owner@example.com",
	})
	require.ErrorIs(t, err, registration.ErrInvalidConfig)
	assert.Nil(t, result)
	assert.Equal(t, 0, transactor.companies.createCalls)
	assert.Equal(t, 0, transactor.users.createCalls)
	assert.Empty(t, transactor.jobs.jobs)
}

func TestServiceRegisterEnqueueError(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, _ := newTestService(t, clock)
	enqueueErr := errors.New("queue unavailable")
	transactor.jobs.err = enqueueErr

	result, err := service.Register(context.Background(), registration.RegisterInput{
		CompanyName: "Acme",
		Subdomain:   "acme",
		Email:       "owner@example.com",
	})
	require.ErrorIs(t, err, enqueueErr)
	assert.Nil(t, result)
	assert.Equal(t, 1, transactor.companies.createCalls)
	assert.Equal(t, 1, transactor.users.createCalls)
	assert.Equal(t, 1, transactor.businessLines.createCalls)
	assert.Equal(t, 0, transactor.audit.createCalls)
	assert.Empty(t, transactor.audit.entries)
	assert.Empty(t, transactor.jobs.jobs)
}

func TestServiceRegisterAuditError(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, _ := newTestService(t, clock)
	auditErr := errors.New("audit unavailable")
	transactor.audit.createErr = auditErr

	result, err := service.Register(context.Background(), registration.RegisterInput{
		CompanyName: "Acme",
		Subdomain:   "acme",
		Email:       "owner@example.com",
	})
	require.ErrorIs(t, err, auditErr)
	assert.Nil(t, result)
	assert.Equal(t, 1, transactor.companies.createCalls)
	assert.Equal(t, 1, transactor.users.createCalls)
	assert.Equal(t, 1, transactor.businessLines.createCalls)
	assert.Equal(t, 1, transactor.audit.createCalls)
}

func TestServiceRegisterMissingAuditRepository(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, _ := newTestService(t, clock)
	transactor.audit = nil

	result, err := service.Register(context.Background(), registration.RegisterInput{
		CompanyName: "Acme",
		Subdomain:   "acme",
		Email:       "owner@example.com",
	})
	require.ErrorIs(t, err, registration.ErrInvalidConfig)
	assert.Nil(t, result)
	assert.Equal(t, 0, transactor.companies.createCalls)
	assert.Equal(t, 0, transactor.users.createCalls)
	assert.Equal(t, 0, transactor.businessLines.createCalls)
	assert.Empty(t, transactor.jobs.jobs)
}

func seedCompanyAndUser(t *testing.T, repos *fakeTransactor, companyState company.State, userState user.State) (company.Company, user.User) {
	t.Helper()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	c := company.Company{
		ID:        uuid.New(),
		Name:      "Acme",
		Domain:    "acme.main-domain.com",
		State:     companyState,
		CreatedAt: now,
		UpdatedAt: now,
	}
	repos.companies.records[c.ID] = c

	u := user.User{
		ID:        uuid.New(),
		CompanyID: c.ID,
		Email:     "owner@example.com",
		State:     userState,
		CreatedAt: now,
		UpdatedAt: now,
	}
	repos.users.records[u.ID] = u

	return c, u
}

func signConfirmToken(t *testing.T, tokens *securetoken.Codec, clock *testClock, c company.Company, u user.User) string {
	t.Helper()

	token, err := tokens.Sign(securetoken.Claims{
		Purpose:   registration.ConfirmTokenPurpose,
		CompanyID: c.ID,
		UserID:    u.ID,
		ExpiresAt: clock.now.Add(time.Hour),
	})
	require.NoError(t, err)

	return token
}

func TestServiceConfirmActivatesCompanyAndUser(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, tokens := newTestService(t, clock)
	c, u := seedCompanyAndUser(t, transactor, company.StatePending, user.StatePending)
	token := signConfirmToken(t, tokens, clock, c, u)

	result, err := service.Confirm(context.Background(), token)
	require.NoError(t, err)
	assert.False(t, result.AlreadyConfirmed)
	assert.Equal(t, company.StateActive, result.Company.State)
	assert.Equal(t, user.StateActive, result.User.State)
	assert.Equal(t, clock.now, result.Company.UpdatedAt)
	assert.Equal(t, clock.now, result.User.UpdatedAt)
	assert.Equal(t, 1, transactor.companies.updateCalls)
	assert.Equal(t, 1, transactor.users.updateCalls)

	require.Len(t, transactor.audit.entries, 2)
	assert.Equal(t, 2, transactor.audit.createCalls)
	actor := audit.UserActor(u.ID)

	companyEntry := transactor.audit.entries[0]
	assert.Equal(t, c.ID, companyEntry.CompanyID)
	assert.Equal(t, actor, companyEntry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, companyEntry.RootEntityType)
	assert.Equal(t, c.ID, companyEntry.RootEntityID)
	assert.Equal(t, audit.EntityTypeCompany, companyEntry.EntityType)
	assert.Equal(t, c.ID, companyEntry.EntityID)
	assert.Equal(t, audit.ActionCompanyStateChanged, companyEntry.Action)
	assert.Equal(t, clock.now, companyEntry.CreatedAt)
	assert.JSONEq(t, `{"state":["pending","active"]}`, string(companyEntry.Changes))

	userEntry := transactor.audit.entries[1]
	assert.Equal(t, c.ID, userEntry.CompanyID)
	assert.Equal(t, actor, userEntry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, userEntry.RootEntityType)
	assert.Equal(t, c.ID, userEntry.RootEntityID)
	assert.Equal(t, audit.EntityTypeUser, userEntry.EntityType)
	assert.Equal(t, u.ID, userEntry.EntityID)
	assert.Equal(t, audit.ActionUserStateChanged, userEntry.Action)
	assert.Equal(t, clock.now, userEntry.CreatedAt)
	assert.JSONEq(t, `{"state":["pending","active"]}`, string(userEntry.Changes))
}

func TestServiceConfirmAuditError(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, tokens := newTestService(t, clock)
	c, u := seedCompanyAndUser(t, transactor, company.StatePending, user.StatePending)
	token := signConfirmToken(t, tokens, clock, c, u)
	auditErr := errors.New("audit unavailable")
	transactor.audit.createErr = auditErr

	result, err := service.Confirm(context.Background(), token)
	require.ErrorIs(t, err, auditErr)
	assert.Nil(t, result)
	assert.Equal(t, 1, transactor.companies.updateCalls)
	assert.Equal(t, 1, transactor.users.updateCalls)
	assert.Equal(t, 1, transactor.audit.createCalls)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceConfirmIsIdempotent(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, tokens := newTestService(t, clock)
	c, u := seedCompanyAndUser(t, transactor, company.StateActive, user.StateActive)
	token := signConfirmToken(t, tokens, clock, c, u)

	result, err := service.Confirm(context.Background(), token)
	require.NoError(t, err)
	assert.True(t, result.AlreadyConfirmed)
	assert.Equal(t, company.StateActive, result.Company.State)
	assert.Equal(t, user.StateActive, result.User.State)
	assert.Equal(t, 0, transactor.companies.updateCalls)
	assert.Equal(t, 0, transactor.users.updateCalls)
	assert.Equal(t, 0, transactor.audit.createCalls)
	assert.Empty(t, transactor.audit.entries)
}

func TestServiceConfirmActivatesOnlyPendingSide(t *testing.T) {
	t.Parallel()

	t.Run("company active, user pending", func(t *testing.T) {
		t.Parallel()

		clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
		service, transactor, tokens := newTestService(t, clock)
		c, u := seedCompanyAndUser(t, transactor, company.StateActive, user.StatePending)
		token := signConfirmToken(t, tokens, clock, c, u)

		result, err := service.Confirm(context.Background(), token)
		require.NoError(t, err)
		assert.False(t, result.AlreadyConfirmed)
		assert.Equal(t, 0, transactor.companies.updateCalls)
		assert.Equal(t, 1, transactor.users.updateCalls)
		assert.Equal(t, user.StateActive, result.User.State)
		require.Len(t, transactor.audit.entries, 1)
		assert.Equal(t, audit.ActionUserStateChanged, transactor.audit.entries[0].Action)
		assert.Equal(t, audit.EntityTypeUser, transactor.audit.entries[0].EntityType)
		assert.Equal(t, u.ID, transactor.audit.entries[0].EntityID)
	})

	t.Run("company pending, user active", func(t *testing.T) {
		t.Parallel()

		clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
		service, transactor, tokens := newTestService(t, clock)
		c, u := seedCompanyAndUser(t, transactor, company.StatePending, user.StateActive)
		token := signConfirmToken(t, tokens, clock, c, u)

		result, err := service.Confirm(context.Background(), token)
		require.NoError(t, err)
		assert.False(t, result.AlreadyConfirmed)
		assert.Equal(t, 1, transactor.companies.updateCalls)
		assert.Equal(t, 0, transactor.users.updateCalls)
		assert.Equal(t, company.StateActive, result.Company.State)
		require.Len(t, transactor.audit.entries, 1)
		assert.Equal(t, audit.ActionCompanyStateChanged, transactor.audit.entries[0].Action)
		assert.Equal(t, audit.EntityTypeCompany, transactor.audit.entries[0].EntityType)
		assert.Equal(t, c.ID, transactor.audit.entries[0].EntityID)
	})
}

func TestServiceConfirmRejectsInactiveAccounts(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		companyState company.State
		userState    user.State
	}{
		{name: "both inactive", companyState: company.StateInactive, userState: user.StateInactive},
		{name: "company inactive", companyState: company.StateInactive, userState: user.StatePending},
		{name: "user inactive", companyState: company.StatePending, userState: user.StateInactive},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
			service, transactor, tokens := newTestService(t, clock)
			c, u := seedCompanyAndUser(t, transactor, tc.companyState, tc.userState)
			token := signConfirmToken(t, tokens, clock, c, u)

			result, err := service.Confirm(context.Background(), token)
			require.ErrorIs(t, err, registration.ErrInvalidToken)
			assert.Nil(t, result)
			assert.Equal(t, 0, transactor.companies.updateCalls)
			assert.Equal(t, 0, transactor.users.updateCalls)
			assert.Empty(t, transactor.audit.entries)
		})
	}
}

func TestServiceConfirmHandlesConcurrentStateConflict(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, tokens := newTestService(t, clock)
	c, u := seedCompanyAndUser(t, transactor, company.StatePending, user.StatePending)
	token := signConfirmToken(t, tokens, clock, c, u)
	transactor.companies.updateErr = company.ErrStateConflict
	transactor.companies.conflictActivates = true

	result, err := service.Confirm(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, company.StateActive, result.Company.State)
	assert.Equal(t, user.StateActive, result.User.State)
	require.Len(t, transactor.audit.entries, 1)
	assert.Equal(t, audit.ActionUserStateChanged, transactor.audit.entries[0].Action)
	assert.Equal(t, audit.EntityTypeUser, transactor.audit.entries[0].EntityType)
	assert.Equal(t, u.ID, transactor.audit.entries[0].EntityID)
}

func TestServiceConfirmRejectsInvalidTokens(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}

	t.Run("expired", func(t *testing.T) {
		t.Parallel()

		service, transactor, tokens := newTestService(t, clock)
		c, u := seedCompanyAndUser(t, transactor, company.StatePending, user.StatePending)
		token, err := tokens.Sign(securetoken.Claims{
			Purpose:   registration.ConfirmTokenPurpose,
			CompanyID: c.ID,
			UserID:    u.ID,
			ExpiresAt: clock.now.Add(-time.Second),
		})
		require.NoError(t, err)

		_, err = service.Confirm(context.Background(), token)
		require.ErrorIs(t, err, securetoken.ErrExpired)
	})

	t.Run("wrong purpose", func(t *testing.T) {
		t.Parallel()

		service, transactor, tokens := newTestService(t, clock)
		c, u := seedCompanyAndUser(t, transactor, company.StatePending, user.StatePending)
		token, err := tokens.Sign(securetoken.Claims{
			Purpose:   "password_reset",
			CompanyID: c.ID,
			UserID:    u.ID,
			ExpiresAt: clock.now.Add(time.Hour),
		})
		require.NoError(t, err)

		_, err = service.Confirm(context.Background(), token)
		require.ErrorIs(t, err, securetoken.ErrWrongPurpose)
	})

	t.Run("unknown company", func(t *testing.T) {
		t.Parallel()

		service, transactor, tokens := newTestService(t, clock)
		_, u := seedCompanyAndUser(t, transactor, company.StatePending, user.StatePending)
		token, err := tokens.Sign(securetoken.Claims{
			Purpose:   registration.ConfirmTokenPurpose,
			CompanyID: uuid.New(),
			UserID:    u.ID,
			ExpiresAt: clock.now.Add(time.Hour),
		})
		require.NoError(t, err)

		_, err = service.Confirm(context.Background(), token)
		require.ErrorIs(t, err, registration.ErrInvalidToken)
	})

	t.Run("user of another company", func(t *testing.T) {
		t.Parallel()

		service, transactor, tokens := newTestService(t, clock)
		c, _ := seedCompanyAndUser(t, transactor, company.StatePending, user.StatePending)
		_, otherUser := seedCompanyAndUser(t, transactor, company.StatePending, user.StatePending)
		token, err := tokens.Sign(securetoken.Claims{
			Purpose:   registration.ConfirmTokenPurpose,
			CompanyID: c.ID,
			UserID:    otherUser.ID,
			ExpiresAt: clock.now.Add(time.Hour),
		})
		require.NoError(t, err)

		_, err = service.Confirm(context.Background(), token)
		require.ErrorIs(t, err, registration.ErrInvalidToken)
	})
}

func TestInspectConfirmToken(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	service, transactor, tokens := newTestService(t, clock)
	c, u := seedCompanyAndUser(t, transactor, company.StatePending, user.StatePending)
	token := signConfirmToken(t, tokens, clock, c, u)

	require.NoError(t, service.InspectConfirmToken(token))
	require.ErrorIs(t, service.InspectConfirmToken("malformed"), securetoken.ErrMalformed)
}
