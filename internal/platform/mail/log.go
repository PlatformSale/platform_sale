package mail

import (
	"context"
	"log/slog"
)

type LogSender struct {
	logger *slog.Logger
}

func NewLogSender(logger *slog.Logger) *LogSender {
	if logger == nil {
		logger = slog.Default()
	}

	return &LogSender{logger: logger}
}

func (s *LogSender) SendConfirmation(_ context.Context, to, companyName, confirmURL string) error {
	s.logger.Info("confirmation email",
		"to", to,
		"company", companyName,
		"confirm_url", confirmURL,
	)

	return nil
}

func (s *LogSender) SendLoginLink(_ context.Context, to, loginURL string) error {
	s.logger.Info("login link email",
		"to", to,
		"login_url", loginURL,
	)

	return nil
}
