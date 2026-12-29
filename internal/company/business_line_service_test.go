package company_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
)

type fakeBusinessLineRepository struct {
	lines            map[uuid.UUID]company.BusinessLine
	activeIDs        []uuid.UUID
	createRes        *company.BusinessLine
	createErr        error
	getErr           error
	updateNameErr    error
	updateStateErr   error
	lastCreated      *company.BusinessLine
	lastUpdatedName  *company.BusinessLine
	lastExpected     *time.Time
	updateNameCalls  int
	updateStateCalls int
	lockCalls        int
}

func newFakeBusinessLineRepository(lines ...company.BusinessLine) *fakeBusinessLineRepository {
	repo := &fakeBusinessLineRepository{lines: make(map[uuid.UUID]company.BusinessLine, len(lines))}
	for _, line := range lines {
		repo.lines[line.ID] = line
		if line.State == company.BusinessLineStateActive {
			repo.activeIDs = append(repo.activeIDs, line.ID)
		}
	}

	return repo
}

func (r *fakeBusinessLineRepository) CreateBusinessLine(_ context.Context, l company.BusinessLine) (*company.BusinessLine, error) {
	if r.createErr != nil {
		return nil, r.createErr
	}
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
	}
	if r.createRes != nil {
		copy := *r.createRes
		l = copy
	}
	r.lastCreated = &l
	r.lines[l.ID] = l
	if l.State == company.BusinessLineStateActive {
		r.activeIDs = append(r.activeIDs, l.ID)
	}

	return &l, nil
}

func (r *fakeBusinessLineRepository) GetBusinessLineByIDForCompany(_ context.Context, id, companyID uuid.UUID) (*company.BusinessLine, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	line, ok := r.lines[id]
	if !ok || line.CompanyID != companyID {
		return nil, company.ErrBusinessLineNotFound
	}

	return &line, nil
}

func (r *fakeBusinessLineRepository) ListBusinessLinesByCompany(_ context.Context, _ uuid.UUID) ([]company.BusinessLine, error) {
	lines := make([]company.BusinessLine, 0, len(r.lines))
	for _, line := range r.lines {
		lines = append(lines, line)
	}

	return lines, nil
}

func (r *fakeBusinessLineRepository) UpdateBusinessLineName(_ context.Context, l company.BusinessLine, expectedUpdatedAt *time.Time) (*company.BusinessLine, error) {
	r.updateNameCalls++
	if r.updateNameErr != nil {
		return nil, r.updateNameErr
	}
	r.lastUpdatedName = &l
	r.lastExpected = expectedUpdatedAt
	r.lines[l.ID] = l

	return &l, nil
}

func (r *fakeBusinessLineRepository) UpdateBusinessLineState(
	_ context.Context,
	id, _ uuid.UUID,
	_, next company.BusinessLineState,
	updatedAt time.Time,
) (*company.BusinessLine, error) {
	r.updateStateCalls++
	if r.updateStateErr != nil {
		return nil, r.updateStateErr
	}
	line := r.lines[id]
	line.State = next
	line.UpdatedAt = updatedAt
	r.lines[id] = line

	return &line, nil
}

func (r *fakeBusinessLineRepository) LockActiveBusinessLinesByCompany(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
	r.lockCalls++
	return r.activeIDs, nil
}

type fakeBusinessLineAuditRecorder struct {
	entries []*audit.Entry
}

func (r *fakeBusinessLineAuditRecorder) Create(_ context.Context, e *audit.Entry) (*audit.Entry, error) {
	r.entries = append(r.entries, e)
	return e, nil
}

type fakeBusinessLineTransactor struct {
	repo  *fakeBusinessLineRepository
	audit *fakeBusinessLineAuditRecorder
}

func (t *fakeBusinessLineTransactor) WithinTx(ctx context.Context, fn func(repos company.BusinessLineRepositories) error) error {
	return fn(company.BusinessLineRepositories{BusinessLines: t.repo, Audit: t.audit})
}

func newBusinessLineServiceForTest(
	repo *fakeBusinessLineRepository,
	now time.Time,
) (*company.BusinessLineService, *fakeBusinessLineAuditRecorder) {
	recorder := &fakeBusinessLineAuditRecorder{}
	transactor := &fakeBusinessLineTransactor{repo: repo, audit: recorder}
	service := company.NewBusinessLineService(repo, transactor, func() time.Time { return now })

	return service, recorder
}

func TestBusinessLineServiceList(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	line := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Main", State: company.BusinessLineStateActive}
	repo := newFakeBusinessLineRepository(line)
	service, _ := newBusinessLineServiceForTest(repo, time.Now())

	lines, err := service.ListBusinessLines(context.Background(), companyID)
	require.NoError(t, err)
	assert.Equal(t, []company.BusinessLine{line}, lines)
}

func TestBusinessLineServiceCreate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	actor := audit.UserActor(uuid.New())
	repo := newFakeBusinessLineRepository()
	service, recorder := newBusinessLineServiceForTest(repo, now)

	created, err := service.CreateBusinessLine(context.Background(), actor, companyID, "  Retail  ")
	require.NoError(t, err)

	require.NotNil(t, created)
	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, companyID, created.CompanyID)
	assert.Equal(t, "Retail", created.Name)
	assert.Equal(t, company.BusinessLineStateActive, created.State)
	assert.Equal(t, now, created.CreatedAt)
	assert.Equal(t, now, created.UpdatedAt)
	require.NotNil(t, repo.lastCreated)
	assert.Equal(t, *created, *repo.lastCreated)

	require.Len(t, recorder.entries, 1)
	entry := recorder.entries[0]
	assert.Equal(t, companyID, entry.CompanyID)
	assert.Equal(t, actor, entry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, entry.RootEntityType)
	assert.Equal(t, companyID, entry.RootEntityID)
	assert.Equal(t, audit.EntityTypeBusinessLine, entry.EntityType)
	assert.Equal(t, created.ID, entry.EntityID)
	assert.Equal(t, audit.ActionBusinessLineCreated, entry.Action)
	assert.JSONEq(t, `{"name":[null,"Retail"],"state":[null,"active"]}`, string(entry.Changes))
}

func TestBusinessLineServiceCreateRejectsInvalidName(t *testing.T) {
	t.Parallel()

	repo := newFakeBusinessLineRepository()
	service, recorder := newBusinessLineServiceForTest(repo, time.Now())

	_, err := service.CreateBusinessLine(context.Background(), audit.UserActor(uuid.New()), uuid.New(), "   ")
	require.ErrorIs(t, err, company.ErrInvalidBusinessLineName)
	assert.Nil(t, repo.lastCreated)
	assert.Empty(t, recorder.entries)
}

func TestBusinessLineServiceUpdateName(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	actor := audit.UserActor(uuid.New())
	line := company.BusinessLine{
		ID:        uuid.New(),
		CompanyID: companyID,
		Name:      "Main",
		State:     company.BusinessLineStateActive,
		CreatedAt: now.Add(-time.Hour),
		UpdatedAt: now.Add(-time.Hour),
	}
	repo := newFakeBusinessLineRepository(line)
	service, recorder := newBusinessLineServiceForTest(repo, now)
	expected := now.Add(-time.Hour)

	updated, err := service.UpdateBusinessLineName(context.Background(), actor, companyID, line.ID, "  Retail  ", &expected)
	require.NoError(t, err)

	require.NotNil(t, updated)
	assert.Equal(t, "Retail", updated.Name)
	assert.Equal(t, now, updated.UpdatedAt)
	assert.Equal(t, 1, repo.updateNameCalls)
	require.NotNil(t, repo.lastUpdatedName)
	assert.Equal(t, "Retail", repo.lastUpdatedName.Name)
	require.NotNil(t, repo.lastExpected)
	assert.True(t, expected.Equal(*repo.lastExpected))

	require.Len(t, recorder.entries, 1)
	entry := recorder.entries[0]
	assert.Equal(t, audit.ActionBusinessLineUpdated, entry.Action)
	assert.Equal(t, audit.EntityTypeBusinessLine, entry.EntityType)
	assert.Equal(t, line.ID, entry.EntityID)
	assert.JSONEq(t, `{"name":["Main","Retail"]}`, string(entry.Changes))
}

func TestBusinessLineServiceUpdateNameUnchangedSkipsWrite(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	line := company.BusinessLine{
		ID:        uuid.New(),
		CompanyID: companyID,
		Name:      "Main",
		State:     company.BusinessLineStateActive,
		CreatedAt: now.Add(-time.Hour),
		UpdatedAt: now.Add(-time.Hour),
	}
	repo := newFakeBusinessLineRepository(line)
	service, recorder := newBusinessLineServiceForTest(repo, now)

	updated, err := service.UpdateBusinessLineName(context.Background(), audit.UserActor(uuid.New()), companyID, line.ID, "Main", nil)
	require.NoError(t, err)
	assert.Equal(t, "Main", updated.Name)
	assert.Equal(t, line.UpdatedAt, updated.UpdatedAt)
	assert.Equal(t, 0, repo.updateNameCalls)
	assert.Empty(t, recorder.entries)
}

func TestBusinessLineServiceUpdateNamePropagatesErrors(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	line := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Main", State: company.BusinessLineStateActive}
	repo := newFakeBusinessLineRepository(line)
	repo.updateNameErr = company.ErrBusinessLineNameTaken
	service, recorder := newBusinessLineServiceForTest(repo, time.Now())

	_, err := service.UpdateBusinessLineName(context.Background(), audit.UserActor(uuid.New()), companyID, line.ID, "Retail", nil)
	require.ErrorIs(t, err, company.ErrBusinessLineNameTaken)
	assert.Empty(t, recorder.entries)
}

func TestBusinessLineServiceTransitionState(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	actor := audit.UserActor(uuid.New())
	first := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Main", State: company.BusinessLineStateActive}
	second := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Retail", State: company.BusinessLineStateActive}
	repo := newFakeBusinessLineRepository(first, second)
	service, _ := newBusinessLineServiceForTest(repo, now)

	_, err := service.TransitionBusinessLineState(context.Background(), actor, companyID, second.ID, company.BusinessLineStateArchived)
	require.NoError(t, err)
	assert.Equal(t, 1, repo.lockCalls)
	assert.Equal(t, 1, repo.updateStateCalls)
}

func TestBusinessLineServiceCannotArchiveLastActiveLine(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	line := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Main", State: company.BusinessLineStateActive}
	repo := newFakeBusinessLineRepository(line)
	service, recorder := newBusinessLineServiceForTest(repo, time.Now())

	_, err := service.TransitionBusinessLineState(
		context.Background(),
		audit.UserActor(uuid.New()),
		companyID,
		line.ID,
		company.BusinessLineStateArchived,
	)
	require.ErrorIs(t, err, company.ErrLastActiveBusinessLine)
	assert.Equal(t, 1, repo.lockCalls)
	assert.Equal(t, 0, repo.updateStateCalls)
	assert.Empty(t, recorder.entries)
}

func TestBusinessLineServiceAllowsArchivingWhenAnotherActiveExists(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	first := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Main", State: company.BusinessLineStateActive}
	second := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Retail", State: company.BusinessLineStateActive}
	repo := newFakeBusinessLineRepository(first, second)
	service, _ := newBusinessLineServiceForTest(repo, time.Now())

	_, err := service.TransitionBusinessLineState(
		context.Background(),
		audit.UserActor(uuid.New()),
		companyID,
		second.ID,
		company.BusinessLineStateArchived,
	)
	require.NoError(t, err)
	assert.Equal(t, 1, repo.updateStateCalls)
}

func TestBusinessLineServiceReactivatesArchivedLine(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	active := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Main", State: company.BusinessLineStateActive}
	archived := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Retail", State: company.BusinessLineStateArchived}
	repo := newFakeBusinessLineRepository(active, archived)
	service, _ := newBusinessLineServiceForTest(repo, time.Now())

	_, err := service.TransitionBusinessLineState(
		context.Background(),
		audit.UserActor(uuid.New()),
		companyID,
		archived.ID,
		company.BusinessLineStateActive,
	)
	require.NoError(t, err)
	assert.Equal(t, 1, repo.updateStateCalls)
}

func TestBusinessLineServiceRejectsInvalidTransition(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	line := company.BusinessLine{ID: uuid.New(), CompanyID: companyID, Name: "Main", State: company.BusinessLineStateActive}
	repo := newFakeBusinessLineRepository(line)
	service, _ := newBusinessLineServiceForTest(repo, time.Now())

	_, err := service.TransitionBusinessLineState(
		context.Background(),
		audit.UserActor(uuid.New()),
		companyID,
		line.ID,
		company.BusinessLineStateActive,
	)
	require.ErrorIs(t, err, company.ErrInvalidBusinessLineTransition)
	assert.Equal(t, 0, repo.updateStateCalls)
}
