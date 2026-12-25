package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/registration"
	"github.com/PlatformSale/platform_sale/internal/registration/jobs"
)

type fakeSender struct {
	to          string
	companyName string
	confirmURL  string
	err         error
	calls       int
}

func (f *fakeSender) SendConfirmation(_ context.Context, to, companyName, confirmURL string) error {
	f.calls++
	f.to = to
	f.companyName = companyName
	f.confirmURL = confirmURL
	return f.err
}

func TestConfirmationEmailWorker(t *testing.T) {
	t.Parallel()

	args := jobs.ConfirmationEmailArgs{
		CompanyID:   uuid.New(),
		UserID:      uuid.New(),
		To:          "owner@example.com",
		CompanyName: "Acme Ltd",
		ConfirmURL:  "https://main-domain.com/join/confirm?token=test",
	}
	sender := &fakeSender{}
	worker := jobs.NewConfirmationEmailWorker(sender)

	err := worker.Work(context.Background(), &river.Job[jobs.ConfirmationEmailArgs]{Args: args})
	require.NoError(t, err)
	assert.Equal(t, 1, sender.calls)
	assert.Equal(t, args.To, sender.to)
	assert.Equal(t, args.CompanyName, sender.companyName)
	assert.Equal(t, args.ConfirmURL, sender.confirmURL)
	assert.Equal(t, jobs.ConfirmationEmailAttempts, args.InsertOpts().MaxAttempts)
}

func TestConfirmationEmailWorkerPropagatesSenderError(t *testing.T) {
	t.Parallel()

	sendErr := errors.New("smtp unavailable")
	sender := &fakeSender{err: sendErr}
	worker := jobs.NewConfirmationEmailWorker(sender)

	err := worker.Work(context.Background(), &river.Job[jobs.ConfirmationEmailArgs]{
		Args: jobs.ConfirmationEmailArgs{To: "owner@example.com"},
	})
	require.ErrorIs(t, err, sendErr)
}

func TestEnqueuerRequiresConfiguration(t *testing.T) {
	t.Parallel()

	enqueuer := jobs.NewEnqueuer(nil, nil)
	err := enqueuer.EnqueueConfirmation(context.Background(), registrationJobForTest())
	require.Error(t, err)
}

func registrationJobForTest() registration.ConfirmationJob {
	return registration.ConfirmationJob{
		CompanyID:   uuid.New(),
		UserID:      uuid.New(),
		To:          "owner@example.com",
		CompanyName: "Acme",
		ConfirmURL:  "https://main-domain.com/join/confirm?token=test",
	}
}
