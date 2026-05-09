package gocronscheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-co-op/gocron"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
)

var (
	ErrLoggerNil                   = errors.New("logger is nil")
	ErrCheckLinkUpdatesUseCaseNil  = errors.New("check link updates use case is nil")
	ErrCheckLinksScheduleInterval  = errors.New("check links schedule interval must be at least 1 second")
	ErrCheckLinksBatchSizeInvalid  = errors.New("check links batch size must be greater than 0")
	ErrCheckLinksWorkersInvalid    = errors.New("check links workers count must be greater than 0")
	ErrContextNil                  = errors.New("context is nil")
	ErrCheckLinksScheduleJobCreate = errors.New("create check links schedule job failed")
)

const MinCheckLinksScheduleInterval = time.Second

type CheckLinkUpdatesUseCase interface {
	Handle(ctx context.Context, cmd command.CheckLinkUpdatesCommand) (command.CheckLinkUpdatesResult, error)
}

type Runner struct {
	logger        *slog.Logger
	useCase       CheckLinkUpdatesUseCase
	checkInterval time.Duration
	batchSize     uint64
	workers       int
	scheduler     *gocron.Scheduler
}

func NewRunner(
	logger *slog.Logger,
	useCase CheckLinkUpdatesUseCase,
	checkInterval time.Duration,
	batchSize uint64,
	workers int,
) (*Runner, error) {
	if logger == nil {
		return nil, ErrLoggerNil
	}

	if useCase == nil {
		return nil, ErrCheckLinkUpdatesUseCaseNil
	}

	if checkInterval < MinCheckLinksScheduleInterval {
		return nil, ErrCheckLinksScheduleInterval
	}

	if batchSize == 0 {
		return nil, ErrCheckLinksBatchSizeInvalid
	}

	if workers <= 0 {
		return nil, ErrCheckLinksWorkersInvalid
	}

	return &Runner{
		logger:        logger,
		useCase:       useCase,
		checkInterval: checkInterval,
		batchSize:     batchSize,
		workers:       workers,
		scheduler:     gocron.NewScheduler(time.UTC),
	}, nil
}

func (r *Runner) Run(ctx context.Context) error {
	if ctx == nil {
		return ErrContextNil
	}

	_, err := r.scheduler.Every(r.checkInterval).SingletonMode().Do(func() {
		result, runErr := r.useCase.Handle(ctx, command.CheckLinkUpdatesCommand{
			BatchSize: r.batchSize,
			Workers:   r.workers,
		})
		if runErr != nil {
			r.logger.Error(
				"check link updates job failed",
				slog.String("error", runErr.Error()),
				slog.Int("checked_links", result.CheckedLinks),
				slog.Int("sent_updates", result.SentUpdates),
				slog.Int("failed_links_count", len(result.FailedLinks)),
				slog.Any("failed_links", result.FailedLinks),
			)

			return
		}

		r.logger.Info(
			"check link updates job completed",
			slog.Int("checked_links", result.CheckedLinks),
			slog.Int("sent_updates", result.SentUpdates),
			slog.Int("failed_links_count", len(result.FailedLinks)),
		)
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCheckLinksScheduleJobCreate, err)
	}

	r.scheduler.StartAsync()
	r.logger.Info("scheduler started", slog.Duration("check_interval", r.checkInterval))

	<-ctx.Done()

	r.scheduler.Stop()
	r.logger.Info("scheduler stopped")

	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("scheduler stopped: %w", ctxErr)
	}

	return nil
}
