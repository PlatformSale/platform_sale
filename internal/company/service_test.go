package company_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
)

type fakeRepository struct {
	created              *company.Company
	createErr            error
	byID                 *company.Company
	byIDErr              error
	byDomain             *company.Company
	domainErr            error
	lastDomain           string
	list                 []company.Company
	listErr              error
	businessLines        []company.BusinessLine
	businessLinesErr     error
	lastBusinessLinesCID uuid.UUID
	updated              *company.Company
	updateErr            error
	lastUpdateID         uuid.UUID
	lastFrom             company.State
	lastTo               company.State
	lastUpdated          time.Time
}

func (f *fakeRepository) Create(_ context.Context, c company.Company) (*company.Company, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}

	c.ID = uuid.New()
	f.created = &c
	return &c, nil
}

func (f *fakeRepository) GetByID(_ context.Context, _ uuid.UUID) (*company.Company, error) {
	if f.byIDErr != nil {
		return nil, f.byIDErr
	}

	return f.byID, nil
}

func (f *fakeRepository) GetByDomain(_ context.Context, domain string) (*company.Company, error) {
	f.lastDomain = domain
	if f.domainErr != nil {
		return nil, f.domainErr
	}

	return f.byDomain, nil
}

func (f *fakeRepository) List(_ context.Context, _, _ int) ([]company.Company, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}

	return f.list, nil
}

func (f *fakeRepository) ListBusinessLinesByCompany(_ context.Context, companyID uuid.UUID) ([]company.BusinessLine, error) {
	f.lastBusinessLinesCID = companyID
	if f.businessLinesErr != nil {
		return nil, f.businessLinesErr
	}

	return f.businessLines, nil
}

func (f *fakeRepository) UpdateState(_ context.Context, id uuid.UUID, currentState, nextState company.State, updatedAt time.Time) (*company.Company, error) {
	f.lastUpdateID = id
	f.lastFrom = currentState
	f.lastTo = nextState
	f.lastUpdated = updatedAt
	if f.updateErr != nil {
		return nil, f.updateErr
	}

	return f.updated, nil
}

func TestServiceCreate(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	repository := &fakeRepository{}
	service := company.NewService(repository, func() time.Time { return fixedNow })

	created, err := service.Create(context.Background(), company.CreateCompanyInput{
		Name:   "  Acme Ltd ",
		Domain: " ACME.example.com ",
	})
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, "Acme Ltd", created.Name)
	assert.Equal(t, "acme.example.com", created.Domain)
	assert.Equal(t, fixedNow, created.CreatedAt)
	assert.Equal(t, fixedNow, created.UpdatedAt)
	require.NotNil(t, repository.created)
	assert.Equal(t, created, repository.created)
}

func TestServiceCreateValidationErrorDoesNotCallRepository(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{}
	service := company.NewService(repository, nil)

	_, err := service.Create(context.Background(), company.CreateCompanyInput{
		Name:   "Acme",
		Domain: "https://acme.example.com",
	})
	require.ErrorIs(t, err, company.ErrInvalidDomain)
	assert.Nil(t, repository.created)
}

func TestServiceCreatePropagatesRepositoryError(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{createErr: company.ErrDomainTaken}
	service := company.NewService(repository, nil)

	_, err := service.Create(context.Background(), company.CreateCompanyInput{
		Name:   "Acme",
		Domain: "acme.example.com",
	})
	require.ErrorIs(t, err, company.ErrDomainTaken)
}

func TestServiceGetByDomainNormalizesDomain(t *testing.T) {
	t.Parallel()

	expected := &company.Company{ID: uuid.New(), Name: "Acme", Domain: "acme.example.com"}
	repository := &fakeRepository{byDomain: expected}
	service := company.NewService(repository, nil)

	found, err := service.GetByDomain(context.Background(), " ACME.Example.com. ")
	require.NoError(t, err)
	assert.Equal(t, expected, found)
	assert.Equal(t, "acme.example.com", repository.lastDomain)
}

func TestServiceGetByDomainRejectsInvalidDomain(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{}
	service := company.NewService(repository, nil)

	_, err := service.GetByDomain(context.Background(), "acme.example.com:8080")
	require.ErrorIs(t, err, company.ErrInvalidDomain)
	assert.Empty(t, repository.lastDomain)
}

func TestServiceList(t *testing.T) {
	t.Parallel()

	expected := []company.Company{{ID: uuid.New(), Name: "Acme", Domain: "acme.example.com"}}
	repository := &fakeRepository{list: expected}
	service := company.NewService(repository, nil)

	companies, err := service.List(context.Background(), 10, 0)
	require.NoError(t, err)
	assert.Equal(t, expected, companies)
}

func TestServiceListBusinessLines(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	expected := []company.BusinessLine{{ID: uuid.New(), CompanyID: companyID, Name: "Main", State: company.BusinessLineStateArchived}}
	repository := &fakeRepository{businessLines: expected}
	service := company.NewService(repository, nil)

	lines, err := service.ListBusinessLines(context.Background(), companyID)
	require.NoError(t, err)
	assert.Equal(t, expected, lines)
	assert.Equal(t, companyID, repository.lastBusinessLinesCID)
}

func TestServiceTransitionState(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	id := uuid.New()
	existing := &company.Company{ID: id, Name: "Acme", Domain: "acme.example.com", State: company.StateInactive}
	updated := &company.Company{ID: id, Name: "Acme", Domain: "acme.example.com", State: company.StateActive, UpdatedAt: fixedNow}
	repository := &fakeRepository{byID: existing, updated: updated}
	service := company.NewService(repository, func() time.Time { return fixedNow })

	result, err := service.TransitionState(context.Background(), id, company.StateActive)
	require.NoError(t, err)
	assert.Equal(t, updated, result)
	assert.Equal(t, id, repository.lastUpdateID)
	assert.Equal(t, company.StateInactive, repository.lastFrom)
	assert.Equal(t, company.StateActive, repository.lastTo)
	assert.Equal(t, fixedNow, repository.lastUpdated)
}

func TestServiceTransitionStateRejectsInvalidTransition(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	existing := &company.Company{ID: id, State: company.StateActive}
	repository := &fakeRepository{byID: existing}
	service := company.NewService(repository, nil)

	_, err := service.TransitionState(context.Background(), id, company.StateActive)
	require.ErrorIs(t, err, company.ErrInvalidTransition)
	assert.Equal(t, uuid.Nil, repository.lastUpdateID)
}

func TestServiceListRejectsInvalidPagination(t *testing.T) {
	t.Parallel()

	service := company.NewService(&fakeRepository{}, nil)

	cases := []struct {
		limit  int
		offset int
	}{
		{limit: 0, offset: 0},
		{limit: -1, offset: 0},
		{limit: 10, offset: -1},
		{limit: math.MaxInt32 + 1, offset: 0},
		{limit: 10, offset: math.MaxInt32 + 1},
	}

	for _, tc := range cases {
		_, err := service.List(context.Background(), tc.limit, tc.offset)
		require.ErrorIs(t, err, company.ErrInvalidPagination)
	}
}
