package kafkain

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"
)

const (
	defaultInitialBackoff = 200 * time.Millisecond
	defaultMaxBackoff     = 2 * time.Second
	backoffMultiplier     = 2
)

type RetryPolicy struct {
	MaxAttempts    int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
}

func (c *Consumer) retryHandle(ctx context.Context, msg *kafka.Message) error {
	var lastErr error

	backoff := c.retryPolicy.InitialBackoff
	if backoff <= 0 {
		backoff = defaultInitialBackoff
	}

	maxBackoff := c.retryPolicy.MaxBackoff
	if maxBackoff <= 0 {
		maxBackoff = defaultMaxBackoff
	}

	for attempt := 1; attempt <= c.retryPolicy.MaxAttempts; attempt++ {
		select {
		case <-ctx.Done():
			return fmt.Errorf("retry cancelled: %w", ctx.Err())
		case <-time.After(backoff):
		}

		err := c.handleMessage(ctx, msg)
		if err == nil {
			c.logger.Info("message handled after retry",
				slog.String("topic", msg.Topic),
				slog.Int("partition", msg.Partition),
				slog.Int64("offset", msg.Offset),
				slog.Int("attempt", attempt),
			)

			return nil
		}

		lastErr = err

		c.logger.Warn("message retry failed",
			slog.String("topic", msg.Topic),
			slog.Int("partition", msg.Partition),
			slog.Int64("offset", msg.Offset),
			slog.Int("attempt", attempt),
			slog.String("error", err.Error()),
		)

		if isPermanentMessageError(err) {
			return err
		}

		backoff *= backoffMultiplier
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}

	return fmt.Errorf("retries exhausted after %d attempts: %w", c.retryPolicy.MaxAttempts, lastErr)
}
