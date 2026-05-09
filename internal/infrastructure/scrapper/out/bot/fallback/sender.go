package fallback

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
)

var (
	ErrPrimaryNil    = errors.New("fallback: primary sender is nil")
	ErrFallbackNil   = errors.New("fallback: fallback sender is nil")
	ErrClassifierNil = errors.New("fallback: classifier is nil")
)

type Sender struct {
	primary  ports.LinkUpdateSender
	fallback ports.LinkUpdateSender
	classify func(error) bool
	logger   *slog.Logger
}

func NewSender(
	primary ports.LinkUpdateSender,
	fallback ports.LinkUpdateSender,
	classify func(error) bool,
	logger *slog.Logger,
) (*Sender, error) {
	if primary == nil {
		return nil, ErrPrimaryNil
	}
	if fallback == nil {
		return nil, ErrFallbackNil
	}
	if classify == nil {
		return nil, ErrClassifierNil
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Sender{
		primary:  primary,
		fallback: fallback,
		classify: classify,
		logger:   logger,
	}, nil
}

func (s *Sender) SendLinkUpdate(ctx context.Context, update ports.LinkUpdate) error {
	primaryErr := s.primary.SendLinkUpdate(ctx, update)
	if primaryErr == nil {
		return nil
	}

	if ctxErr := ctx.Err(); ctxErr != nil && errors.Is(ctxErr, context.Canceled) {
		return fmt.Errorf("primary sender: %w", primaryErr)
	}

	if !s.classify(primaryErr) {
		return fmt.Errorf("primary sender: %w", primaryErr)
	}

	s.logger.WarnContext(ctx, "primary sender failed, falling back",
		slog.Any("error", primaryErr),
		slog.String("link_url", update.LinkURL),
	)

	if fallbackErr := s.fallback.SendLinkUpdate(ctx, update); fallbackErr != nil {
		s.logger.ErrorContext(ctx, "fallback sender failed",
			slog.Any("primary_error", primaryErr),
			slog.Any("fallback_error", fallbackErr),
			slog.String("link_url", update.LinkURL),
		)
		return fmt.Errorf("primary: %w; fallback: %w", primaryErr, fallbackErr)
	}

	return nil
}
