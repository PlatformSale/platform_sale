package audit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
)

type fakeRepository struct {
	createErr      error
	listEntries    []audit.Entry
	listErr        error
	listCompanyID  uuid.UUID
	listFilter     audit.Filter
	listLimit      int
	listOffset     int
	countTotal     int64
	countErr       error
	countCompanyID uuid.UUID
	countFilter    audit.Filter
}

func (r *fakeRepository) Create(_ context.Context, e *audit.Entry) (*audit.Entry, error) {
	if r.createErr != nil {
		return nil, r.createErr
	}

	return e, nil
}

func (r *fakeRepository) List(_ context.Context, companyID uuid.UUID, filter audit.Filter, limit, offset int) ([]audit.Entry, error) {
	r.listCompanyID = companyID
	r.listFilter = filter
	r.listLimit = limit
	r.listOffset = offset
	if r.listErr != nil {
		return nil, r.listErr
	}

	return r.listEntries, nil
}

func (r *fakeRepository) Count(_ context.Context, companyID uuid.UUID, filter audit.Filter) (int64, error) {
	r.countCompanyID = companyID
	r.countFilter = filter
	if r.countErr != nil {
		return 0, r.countErr
	}

	return r.countTotal, nil
}

type fakeLabelResolver struct {
	calls     int
	companyID uuid.UUID
	actors    []audit.Actor
	labels    map[audit.Actor]*string
	err       error
}

func (r *fakeLabelResolver) Resolve(_ context.Context, companyID uuid.UUID, actors []audit.Actor) (map[audit.Actor]*string, error) {
	r.calls++
	r.companyID = companyID
	r.actors = actors
	if r.err != nil {
		return nil, r.err
	}

	return r.labels, nil
}

func sampleEntry(actor audit.Actor, createdAt time.Time) audit.Entry {
	return audit.Entry{
		ID:             uuid.New(),
		CompanyID:      uuid.New(),
		Actor:          actor,
		RootEntityType: "customer",
		RootEntityID:   uuid.New(),
		EntityType:     "customer",
		EntityID:       uuid.New(),
		Action:         "customer.created",
		Changes:        audit.Changes(`{"name":[null,"Acme"]}`),
		CreatedAt:      createdAt,
	}
}

func TestServiceListResolvesLabelsOncePerActor(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	userID := uuid.New()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	userEntry := sampleEntry(audit.UserActor(userID), now)
	userEntry.CompanyID = companyID
	systemEntry := sampleEntry(audit.SystemActor(), now.Add(-time.Minute))
	systemEntry.CompanyID = companyID

	repository := &fakeRepository{
		listEntries: []audit.Entry{userEntry, userEntry, systemEntry},
		countTotal:  3,
	}
	email := "user@example.com"
	system := "System"
	resolver := &fakeLabelResolver{
		labels: map[audit.Actor]*string{
			userEntry.Actor:   &email,
			systemEntry.Actor: &system,
		},
	}
	service, err := audit.NewService(repository, resolver)
	require.NoError(t, err)

	result, err := service.List(t.Context(), companyID, audit.Filter{}, 20, 0)
	require.NoError(t, err)

	assert.Equal(t, companyID, repository.listCompanyID)
	assert.Equal(t, 20, repository.listLimit)
	assert.Equal(t, 0, repository.listOffset)
	assert.Equal(t, companyID, repository.countCompanyID)
	assert.Equal(t, int64(3), result.Total)
	require.Len(t, result.Entries, 3)
	require.NotNil(t, result.Entries[0].ActorLabel)
	assert.Equal(t, "user@example.com", *result.Entries[0].ActorLabel)
	require.NotNil(t, result.Entries[1].ActorLabel)
	assert.Equal(t, "user@example.com", *result.Entries[1].ActorLabel)
	require.NotNil(t, result.Entries[2].ActorLabel)
	assert.Equal(t, "System", *result.Entries[2].ActorLabel)

	assert.Equal(t, 1, resolver.calls)
	assert.ElementsMatch(t, []audit.Actor{userEntry.Actor, systemEntry.Actor}, resolver.actors)
	assert.Equal(t, companyID, resolver.companyID)
}

func TestServiceListErrors(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	t.Run("invalid pagination", func(t *testing.T) {
		t.Parallel()

		repository := &fakeRepository{}
		service, err := audit.NewService(repository, &fakeLabelResolver{})
		require.NoError(t, err)

		_, err = service.List(t.Context(), companyID, audit.Filter{}, 0, 0)
		require.Error(t, err)
		assert.ErrorIs(t, err, audit.ErrInvalidPagination)
	})

	t.Run("invalid filter", func(t *testing.T) {
		t.Parallel()

		repository := &fakeRepository{}
		service, err := audit.NewService(repository, &fakeLabelResolver{})
		require.NoError(t, err)

		_, err = service.List(t.Context(), companyID, audit.Filter{
			Root: &audit.EntityRef{Type: "customer", ID: uuid.Nil},
		}, 20, 0)
		require.Error(t, err)
		assert.ErrorIs(t, err, audit.ErrInvalidFilter)
	})

	t.Run("repository list error", func(t *testing.T) {
		t.Parallel()

		repository := &fakeRepository{listErr: errors.New("db down")}
		service, err := audit.NewService(repository, &fakeLabelResolver{})
		require.NoError(t, err)

		_, err = service.List(t.Context(), companyID, audit.Filter{}, 20, 0)
		require.Error(t, err)
	})

	t.Run("repository count error", func(t *testing.T) {
		t.Parallel()

		repository := &fakeRepository{countErr: errors.New("db down")}
		service, err := audit.NewService(repository, &fakeLabelResolver{})
		require.NoError(t, err)

		_, err = service.List(t.Context(), companyID, audit.Filter{}, 20, 0)
		require.Error(t, err)
	})

	t.Run("resolver error propagates", func(t *testing.T) {
		t.Parallel()

		entry := sampleEntry(audit.UserActor(uuid.New()), now)
		repository := &fakeRepository{listEntries: []audit.Entry{entry}}
		resolver := &fakeLabelResolver{err: errors.New("lookup failed")}
		service, err := audit.NewService(repository, resolver)
		require.NoError(t, err)

		_, err = service.List(t.Context(), companyID, audit.Filter{}, 20, 0)
		require.Error(t, err)
	})

	t.Run("requires repository and resolver", func(t *testing.T) {
		t.Parallel()

		_, err := audit.NewService(nil, &fakeLabelResolver{})
		require.Error(t, err)

		_, err = audit.NewService(&fakeRepository{}, nil)
		require.Error(t, err)
	})
}
