package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	scrapperconfig "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
)

var (
	ErrLoggerNil                   = errors.New("logger is nil")
	ErrOutboxRepositoryNil         = errors.New("outbox repository is nil")
	ErrEventPublisherNil           = errors.New("event publisher is nil")
	ErrOutboxPollIntervalInvalid   = errors.New("outbox poll interval must be greater than 0")
	ErrOutboxBatchSizeInvalid      = errors.New("outbox batch size must be greater than 0")
	ErrOutboxPublishBatchInvalid   = errors.New("outbox publish batch size must be greater than 0")
	ErrOutboxWorkersInvalid        = errors.New("outbox workers count must be greater than 0")
	ErrOutboxReserveTTLInvalid     = errors.New("outbox reserve ttl must be greater than 0")
	ErrOutboxMaxAttemptsInvalid    = errors.New("outbox max attempts must be greater than 0")
	ErrOutboxInitialBackoffInvalid = errors.New("outbox initial backoff must be greater than 0")
	ErrOutboxMaxBackoffInvalid     = errors.New("outbox max backoff must be greater than 0")
	ErrContextNil                  = errors.New("context is nil")
)

type Repository interface {
	ReservePending(ctx context.Context, limit uint64, reserveTTL time.Duration) ([]*contracts.OutboxEvent, error)
	MarkSent(ctx context.Context, events []*contracts.OutboxEvent) error
	MarkRetry(ctx context.Context, events []*contracts.OutboxEvent, lastErr error) error
	MarkFailed(ctx context.Context, events []*contracts.OutboxEvent, lastErr error) error
}

type Publisher interface {
	PublishBatch(ctx context.Context, events []*contracts.OutboxEvent) error
}

type Runner struct {
	logger     *slog.Logger
	repository Repository
	publisher  Publisher
	config     scrapperconfig.OutboxRunnerConfig
}

func NewRunner(
	logger *slog.Logger,
	repository Repository,
	publisher Publisher,
	config scrapperconfig.OutboxRunnerConfig,
) (*Runner, error) {
	if logger == nil {
		return nil, ErrLoggerNil
	}

	if repository == nil {
		return nil, ErrOutboxRepositoryNil
	}

	if publisher == nil {
		return nil, ErrEventPublisherNil
	}

	if err := validateConfig(config); err != nil {
		return nil, err
	}

	return &Runner{
		logger:     logger,
		repository: repository,
		publisher:  publisher,
		config:     config,
	}, nil
}

func (r *Runner) RunOnce(ctx context.Context) error {
	if err := r.ProcessBatch(ctx); err != nil {
		r.logger.Error("outbox batch failed", slog.Any("error", err))
		return err
	}

	return nil
}

func (r *Runner) PollInterval() time.Duration {
	return r.config.PollInterval
}

func (r *Runner) ProcessBatch(ctx context.Context) error {
	if ctx == nil {
		return ErrContextNil
	}

	events, err := r.repository.ReservePending(ctx, r.config.BatchSize, r.config.ReserveTTL)
	if err != nil {
		return fmt.Errorf("reserve pending outbox events: %w", err)
	}

	return r.processEventBatches(ctx, splitEvents(events, r.config.PublishBatchSize))
}

func (r *Runner) processEventBatches(ctx context.Context, batches [][]*contracts.OutboxEvent) error {
	if len(batches) == 0 {
		return nil
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("outbox runner context: %w", err)
	}

	workers := r.config.Workers
	if workers > len(batches) {
		workers = len(batches)
	}

	jobs := make(chan []*contracts.OutboxEvent, len(batches))
	errs := make(chan error, len(batches))

	for _, batch := range batches {
		jobs <- batch
	}

	close(jobs)

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for batch := range jobs {
				if err := r.processEventBatch(ctx, batch); err != nil {
					errs <- err
				}
			}
		}()
	}

	wg.Wait()
	close(errs)

	var joinedErr error
	for err := range errs {
		joinedErr = errors.Join(joinedErr, err)
	}

	return joinedErr
}

func (r *Runner) processEventBatch(ctx context.Context, batch []*contracts.OutboxEvent) error {
	if len(batch) == 0 {
		return nil
	}

	pending := append([]*contracts.OutboxEvent(nil), batch...)
	backoff := r.config.InitialBackoff

	for len(pending) > 0 {
		err := r.publisher.PublishBatch(ctx, pending)
		if err == nil {
			if markErr := r.repository.MarkSent(ctx, pending); markErr != nil {
				return fmt.Errorf("mark outbox events sent: %w", markErr)
			}

			return nil
		}

		retryable, failed := r.registerPublishFailure(pending, err)
		if len(failed) > 0 {
			if markErr := r.repository.MarkFailed(ctx, failed, err); markErr != nil {
				return fmt.Errorf("mark outbox events failed: %w", markErr)
			}
		}

		if len(retryable) == 0 {
			return nil
		}

		if markErr := r.repository.MarkRetry(ctx, retryable, err); markErr != nil {
			return fmt.Errorf("mark outbox events retry: %w", markErr)
		}

		if waitErr := waitBackoff(ctx, backoff); waitErr != nil {
			return waitErr
		}

		pending = retryable
		backoff = nextBackoff(backoff, r.config.MaxBackoff)
	}

	return nil
}

func (r *Runner) registerPublishFailure(
	events []*contracts.OutboxEvent,
	cause error,
) ([]*contracts.OutboxEvent, []*contracts.OutboxEvent) {
	retryable := make([]*contracts.OutboxEvent, 0, len(events))
	failed := make([]*contracts.OutboxEvent, 0, len(events))

	for _, event := range events {
		event.Attempts++
		r.logPublishError(event, cause)

		if event.Attempts >= r.config.MaxAttempts {
			failed = append(failed, event)
			continue
		}

		retryable = append(retryable, event)
	}

	return retryable, failed
}

func (r *Runner) logPublishError(event *contracts.OutboxEvent, cause error) {
	r.logger.Error(
		"publish outbox event failed",
		slog.String("event_id", event.ID.String()),
		slog.String("event_type", event.EventType.String()),
		slog.Int("attempt", event.Attempts),
		slog.Int("max_attempts", r.config.MaxAttempts),
		slog.Any("error", cause),
	)
}

func validateConfig(config scrapperconfig.OutboxRunnerConfig) error {
	if config.PollInterval <= 0 {
		return ErrOutboxPollIntervalInvalid
	}

	if config.BatchSize == 0 {
		return ErrOutboxBatchSizeInvalid
	}

	if config.PublishBatchSize == 0 {
		return ErrOutboxPublishBatchInvalid
	}

	if config.Workers <= 0 {
		return ErrOutboxWorkersInvalid
	}

	if config.ReserveTTL <= 0 {
		return ErrOutboxReserveTTLInvalid
	}

	if config.MaxAttempts <= 0 {
		return ErrOutboxMaxAttemptsInvalid
	}

	if config.InitialBackoff <= 0 {
		return ErrOutboxInitialBackoffInvalid
	}

	if config.MaxBackoff <= 0 || config.MaxBackoff < config.InitialBackoff {
		return ErrOutboxMaxBackoffInvalid
	}

	return nil
}

func waitBackoff(ctx context.Context, backoff time.Duration) error {
	timer := time.NewTimer(backoff)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("backoff cancelled: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

const backoffGrowthFactor = 2

func nextBackoff(current, maxBackoff time.Duration) time.Duration {
	next := current * backoffGrowthFactor
	if next > maxBackoff {
		return maxBackoff
	}

	return next
}

func splitEvents(events []*contracts.OutboxEvent, batchSize uint64) [][]*contracts.OutboxEvent {
	if len(events) == 0 {
		return nil
	}

	size := len(events)
	if batchSize > 0 && batchSize < uint64(len(events)) {
		//nolint:gosec // batchSize is known to be lower than len(events), so it fits into int here.
		size = int(batchSize)
	}

	batches := make([][]*contracts.OutboxEvent, 0, (len(events)+size-1)/size)
	for start := 0; start < len(events); start += size {
		end := start + size
		if end > len(events) {
			end = len(events)
		}

		batches = append(batches, events[start:end])
	}

	return batches
}
