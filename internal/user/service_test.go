package user_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/user"
)

type fakeRepository struct {
	created       *user.User
	createErr     error
	byID          *user.User
	byIDErr       error
	byEmail       *user.User
	emailErr      error
	lastEmail     string
	lookupCompany uuid.UUID
	lastCompanyID uuid.UUID
	list          []user.User
	listErr       error
	updateErr     error
	updatedID     uuid.UUID
	updatedFrom   user.State
	updatedTo     user.State
	updatedAt     time.Time
}

func (f *fakeRepository) Create(_ context.Context, u user.User) (*user.User, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}

	u.ID = uuid.New()
	f.created = &u
	return &u, nil
}

func (f *fakeRepository) GetByID(_ context.Context, _ uuid.UUID) (*user.User, error) {
	if f.byIDErr != nil {
		return nil, f.byIDErr
	}

	return f.byID, nil
}

func (f *fakeRepository) GetByCompanyAndEmail(_ context.Context, companyID uuid.UUID, email string) (*user.User, error) {
	f.lookupCompany = companyID
	f.lastEmail = email
	if f.emailErr != nil {
		return nil, f.emailErr
	}

	return f.byEmail, nil
}

func (f *fakeRepository) ListByCompany(_ context.Context, companyID uuid.UUID, _, _ int) ([]user.User, error) {
	f.lastCompanyID = companyID
	if f.listErr != nil {
		return nil, f.listErr
	}

	return f.list, nil
}

func (f *fakeRepository) UpdateState(_ context.Context, id uuid.UUID, currentState, nextState user.State, updatedAt time.Time) (*user.User, error) {
	f.updatedID = id
	f.updatedFrom = currentState
	f.updatedTo = nextState
	f.updatedAt = updatedAt
	if f.updateErr != nil {
		return nil, f.updateErr
	}

	var updated user.User
	if f.byID != nil {
		updated = *f.byID
	}
	updated.ID = id
	updated.State = nextState
	updated.UpdatedAt = updatedAt
	return &updated, nil
}

func TestServiceCreate(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	companyID := uuid.New()
	repository := &fakeRepository{}
	service := user.NewService(repository, func() time.Time { return fixedNow })

	created, err := service.Create(context.Background(), user.CreateUserInput{
		CompanyID: companyID,
		Email:     "  User@Example.com ",
	})
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, companyID, created.CompanyID)
	assert.Equal(t, "user@example.com", created.Email)
	assert.Equal(t, user.StateInactive, created.State)
	assert.Equal(t, fixedNow, created.CreatedAt)
	assert.Equal(t, fixedNow, created.UpdatedAt)
	require.NotNil(t, repository.created)
	assert.Equal(t, created, repository.created)
}

func TestServiceCreateValidationErrorDoesNotCallRepository(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{}
	service := user.NewService(repository, nil)

	_, err := service.Create(context.Background(), user.CreateUserInput{
		CompanyID: uuid.New(),
		Email:     "not-an-email",
	})
	require.ErrorIs(t, err, user.ErrInvalidEmail)
	assert.Nil(t, repository.created)
}

func TestServiceCreatePropagatesRepositoryError(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{createErr: user.ErrEmailTaken}
	service := user.NewService(repository, nil)

	_, err := service.Create(context.Background(), user.CreateUserInput{
		CompanyID: uuid.New(),
		Email:     "user@example.com",
	})
	require.ErrorIs(t, err, user.ErrEmailTaken)
}

func TestServiceGetByCompanyAndEmailNormalizesEmail(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	expected := &user.User{ID: uuid.New(), CompanyID: companyID, Email: "user@example.com"}
	repository := &fakeRepository{byEmail: expected}
	service := user.NewService(repository, nil)

	found, err := service.GetByCompanyAndEmail(context.Background(), companyID, " User@Example.com. ")
	require.NoError(t, err)
	assert.Equal(t, expected, found)
	assert.Equal(t, companyID, repository.lookupCompany)
	assert.Equal(t, "user@example.com", repository.lastEmail)
}

func TestServiceGetByCompanyAndEmailRejectsInvalidEmail(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{}
	service := user.NewService(repository, nil)

	_, err := service.GetByCompanyAndEmail(context.Background(), uuid.New(), "user@example.com:8080")
	require.ErrorIs(t, err, user.ErrInvalidEmail)
	assert.Empty(t, repository.lastEmail)
}

func TestServiceListByCompany(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	expected := []user.User{{ID: uuid.New(), CompanyID: companyID, Email: "user@example.com"}}
	repository := &fakeRepository{list: expected}
	service := user.NewService(repository, nil)

	users, err := service.ListByCompany(context.Background(), companyID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, expected, users)
	assert.Equal(t, companyID, repository.lastCompanyID)
}

func TestServiceListByCompanyRejectsInvalidPagination(t *testing.T) {
	t.Parallel()

	service := user.NewService(&fakeRepository{}, nil)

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
		_, err := service.ListByCompany(context.Background(), uuid.New(), tc.limit, tc.offset)
		require.ErrorIs(t, err, user.ErrInvalidPagination)
	}
}

func TestServiceTransitionState(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	id := uuid.New()
	repository := &fakeRepository{byID: &user.User{
		ID:        id,
		CompanyID: uuid.New(),
		Email:     "user@example.com",
		State:     user.StateInactive,
	}}
	service := user.NewService(repository, func() time.Time { return fixedNow })

	updated, err := service.TransitionState(context.Background(), id, user.StateActive)
	require.NoError(t, err)

	assert.Equal(t, user.StateActive, updated.State)
	assert.Equal(t, fixedNow, updated.UpdatedAt)
	assert.Equal(t, id, repository.updatedID)
	assert.Equal(t, user.StateInactive, repository.updatedFrom)
	assert.Equal(t, user.StateActive, repository.updatedTo)
	assert.Equal(t, fixedNow, repository.updatedAt)
}

func TestServiceTransitionStateRejectsInvalidTransition(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	repository := &fakeRepository{byID: &user.User{
		ID:    id,
		Email: "user@example.com",
		State: user.StateActive,
	}}
	service := user.NewService(repository, nil)

	_, err := service.TransitionState(context.Background(), id, user.StateActive)
	require.ErrorIs(t, err, user.ErrInvalidTransition)
	assert.Equal(t, uuid.Nil, repository.updatedID)
}

func TestServiceTransitionStatePropagatesNotFound(t *testing.T) {
	t.Parallel()

	repository := &fakeRepository{byIDErr: user.ErrNotFound}
	service := user.NewService(repository, nil)

	_, err := service.TransitionState(context.Background(), uuid.New(), user.StateActive)
	require.ErrorIs(t, err, user.ErrNotFound)
	assert.Equal(t, uuid.Nil, repository.updatedID)
}
