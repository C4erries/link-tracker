package linkchecker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
)

var (
	ErrLoggerNil                   = errors.New("logger is nil")
	ErrLinkCheckerUseCaseNil       = errors.New("link checker use case is nil")
	ErrLinkCheckerScheduleInterval = errors.New("link checker schedule interval must be at least 1 second")
	ErrLinkCheckerBatchSizeInvalid = errors.New("link checker batch size must be greater than 0")
	ErrLinkCheckerWorkersInvalid   = errors.New("link checker workers count must be greater than 0")
	ErrContextNil                  = errors.New("context is nil")
)

const MinLinkCheckerScheduleInterval = time.Second

type UseCase interface {
	Handle(ctx context.Context, cmd command.CheckLinkUpdatesCommand) (command.CheckLinkUpdatesResult, error)
}

type Runner struct {
	logger        *slog.Logger
	useCase       UseCase
	checkInterval time.Duration
	batchSize     uint64
	workers       int
}

func NewRunner(
	logger *slog.Logger,
	useCase UseCase,
	checkInterval time.Duration,
	batchSize uint64,
	workers int,
) (*Runner, error) {
	if logger == nil {
		return nil, ErrLoggerNil
	}

	if useCase == nil {
		return nil, ErrLinkCheckerUseCaseNil
	}

	if checkInterval < MinLinkCheckerScheduleInterval {
		return nil, ErrLinkCheckerScheduleInterval
	}

	if batchSize == 0 {
		return nil, ErrLinkCheckerBatchSizeInvalid
	}

	if workers <= 0 {
		return nil, ErrLinkCheckerWorkersInvalid
	}

	return &Runner{
		logger:        logger,
		useCase:       useCase,
		checkInterval: checkInterval,
		batchSize:     batchSize,
		workers:       workers,
	}, nil
}

func (r *Runner) RunOnce(ctx context.Context) error {
	if ctx == nil {
		return ErrContextNil
	}

	result, err := r.useCase.Handle(ctx, command.CheckLinkUpdatesCommand{
		BatchSize: r.batchSize,
		Workers:   r.workers,
	})
	if err != nil {
		r.logger.Error(
			"link checker job failed",
			slog.String("error", err.Error()),
			slog.Int("checked_links", result.CheckedLinks),
			slog.Int("sent_updates", result.SentUpdates),
			slog.Int("failed_links_count", len(result.FailedLinks)),
			slog.Any("failed_links", result.FailedLinks),
		)

		return fmt.Errorf("link checker handle: %w", err)
	}

	r.logger.Info(
		"link checker job completed",
		slog.Int("checked_links", result.CheckedLinks),
		slog.Int("sent_updates", result.SentUpdates),
		slog.Int("failed_links_count", len(result.FailedLinks)),
	)

	return nil
}

func (r *Runner) CheckInterval() time.Duration {
	return r.checkInterval
}
