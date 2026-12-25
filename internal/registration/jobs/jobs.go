package jobs

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/PlatformSale/platform_sale/internal/registration"
)

const (
	ConfirmationEmailKind     = "registration_confirmation_email"
	ConfirmationEmailAttempts = 5
)

type ConfirmationEmailArgs struct {
	CompanyID   uuid.UUID `json:"company_id"`
	UserID      uuid.UUID `json:"user_id"`
	To          string    `json:"to"`
	CompanyName string    `json:"company_name"`
	ConfirmURL  string    `json:"confirm_url"`
}

func (ConfirmationEmailArgs) Kind() string {
	return ConfirmationEmailKind
}

func (ConfirmationEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: ConfirmationEmailAttempts}
}

type ConfirmationEmailWorker struct {
	river.WorkerDefaults[ConfirmationEmailArgs]

	sender registration.EmailSender
}

func NewConfirmationEmailWorker(sender registration.EmailSender) *ConfirmationEmailWorker {
	return &ConfirmationEmailWorker{sender: sender}
}

func (w *ConfirmationEmailWorker) Work(ctx context.Context, job *river.Job[ConfirmationEmailArgs]) error {
	if w.sender == nil {
		return errors.New("confirmation email sender is not configured")
	}
	if err := w.sender.SendConfirmation(ctx, job.Args.To, job.Args.CompanyName, job.Args.ConfirmURL); err != nil {
		return fmt.Errorf("send confirmation email: %w", err)
	}

	return nil
}

type Enqueuer struct {
	client *river.Client[pgx.Tx]
	tx     pgx.Tx
}

func NewEnqueuer(client *river.Client[pgx.Tx], tx pgx.Tx) *Enqueuer {
	return &Enqueuer{
		client: client,
		tx:     tx,
	}
}

func (e *Enqueuer) EnqueueConfirmation(ctx context.Context, job registration.ConfirmationJob) error {
	if e == nil || e.client == nil || e.tx == nil {
		return errors.New("confirmation job enqueuer is not configured")
	}

	if _, err := e.client.InsertTx(ctx, e.tx, ConfirmationEmailArgs{
		CompanyID:   job.CompanyID,
		UserID:      job.UserID,
		To:          job.To,
		CompanyName: job.CompanyName,
		ConfirmURL:  job.ConfirmURL,
	}, nil); err != nil {
		return fmt.Errorf("insert confirmation email job: %w", err)
	}

	return nil
}
