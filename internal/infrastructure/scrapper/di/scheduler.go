package di

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-co-op/gocron"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/scheduler/linkchecker"
	outboxscheduler "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/scheduler/outbox"
	kafkaoutbox "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/kafka"
)

var errSchedulerJobNil = errors.New("scheduler job is nil")

type scheduledJob struct {
	name     string
	interval time.Duration
	run      func(ctx context.Context) error
}

type scrapperSchedulerRunner struct {
	logger    *slog.Logger
	scheduler *gocron.Scheduler
	jobs      []scheduledJob
}

func newSchedulerRunner(
	baseLogger *slog.Logger,
	cfg *config.Config,
	linkCheckerUseCase linkchecker.UseCase,
	repository scrapperRepository,
) (SchedulerRunner, func() error, error) {
	scheduler := gocron.NewScheduler(time.UTC)

	linkCheckerRunner, err := linkchecker.NewRunner(
		baseLogger.With(slog.String("component", "link_checker_runner")),
		linkCheckerUseCase,
		time.Duration(cfg.Scheduler.CheckIntervalSec)*time.Second,
		//nolint:gosec // scheduler.batch_size is validated in config before container construction.
		uint64(cfg.Scheduler.BatchSize),
		cfg.Scheduler.Workers,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("create link checker runner: %w", err)
	}

	jobs := []scheduledJob{
		{
			name:     "link_checker",
			interval: linkCheckerRunner.CheckInterval(),
			run:      linkCheckerRunner.RunOnce,
		},
	}

	var closeFn func() error

	if cfg.Bot.Notifications.Transport == config.TransportOutbox {
		outboxRunner, outboxCloseFn, outboxErr := newOutboxRunner(baseLogger, cfg, repository)
		if outboxErr != nil {
			return nil, nil, outboxErr
		}

		jobs = append(jobs, scheduledJob{
			name:     "outbox",
			interval: outboxRunner.PollInterval(),
			run:      outboxRunner.RunOnce,
		})

		closeFn = outboxCloseFn
	}

	return &scrapperSchedulerRunner{
		logger:    baseLogger.With(slog.String("component", "scrapper_scheduler")),
		scheduler: scheduler,
		jobs:      jobs,
	}, closeFn, nil
}

func newOutboxRunner(
	baseLogger *slog.Logger,
	cfg *config.Config,
	repository scrapperRepository,
) (*outboxscheduler.Runner, func() error, error) {
	outboxRepository, ok := repository.(outboxscheduler.Repository)
	if !ok {
		return nil, nil, errors.New("outbox notifications require outbox-capable repository")
	}

	if err := checkSchemaRegistryDependency(&cfg.Bot.Notifications.Kafka, cfg.Reliability); err != nil {
		return nil, nil, fmt.Errorf("check schema registry dependency: %w", err)
	}

	publisher, err := kafkaoutbox.NewPublisher(&cfg.Bot.Notifications.Kafka)
	if err != nil {
		return nil, nil, fmt.Errorf("create outbox kafka publisher: %w", err)
	}

	outboxRunner, err := outboxscheduler.NewRunner(
		baseLogger.With(slog.String("component", "outbox_runner")),
		outboxRepository,
		publisher,
		cfg.Scheduler.Outbox.RunnerConfig(),
	)
	if err != nil {
		_ = publisher.Close()
		return nil, nil, fmt.Errorf("create outbox runner: %w", err)
	}

	return outboxRunner, publisher.Close, nil
}

func (r *scrapperSchedulerRunner) Run(ctx context.Context) error {
	for _, job := range r.jobs {
		if job.run == nil {
			return errSchedulerJobNil
		}

		_, err := r.scheduler.Every(job.interval).SingletonMode().Do(func() {
			_ = job.run(ctx)
		})
		if err != nil {
			return fmt.Errorf("register scheduler job %s: %w", job.name, err)
		}

		r.logger.Info(
			"scrapper scheduler job registered",
			slog.String("job", job.name),
			slog.Duration("interval", job.interval),
		)
	}

	r.scheduler.StartAsync()
	r.logger.Info("scrapper scheduler started", slog.Int("jobs", len(r.jobs)))

	<-ctx.Done()

	r.scheduler.Stop()
	r.logger.Info("scrapper scheduler stopped")

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("scheduler context: %w", err)
	}

	return nil
}
