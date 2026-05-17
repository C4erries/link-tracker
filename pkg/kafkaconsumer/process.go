package kafkaconsumer

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/segmentio/kafka-go"
)

func (c *Consumer[E]) handleMessage(ctx context.Context, msg *kafka.Message) error {
	if msg == nil {
		return ErrKafkaMessageNil
	}

	event, err := c.decoder.Decode(ctx, msg.Value)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrEventUnmarshalFailed, err)
	}

	if c.validator != nil {
		if validateErr := c.validator.Validate(event); validateErr != nil {
			return fmt.Errorf("%w: %w", ErrEventValidationFailed, validateErr)
		}
	}

	if handleErr := c.handler.Handle(ctx, event); handleErr != nil {
		return fmt.Errorf("handle event: %w", handleErr)
	}

	return nil
}

func (c *Consumer[E]) ProcessMessage(ctx context.Context, msg *kafka.Message) error {
	if msg == nil {
		return ErrKafkaMessageNil
	}

	err := c.handleMessage(ctx, msg)
	if err == nil {
		return c.commitMessage(ctx, msg)
	}

	if c.isPermanent(err) {
		c.logger.Error("message is permanent failed, sending to dlq",
			slog.String("topic", msg.Topic),
			slog.Int("partition", msg.Partition),
			slog.Int64("offset", msg.Offset),
			slog.String("error", err.Error()),
		)

		if dlqErr := c.dlq.Publish(ctx, msg, err); dlqErr != nil {
			return fmt.Errorf("publish to dlq: %w", dlqErr)
		}

		return c.commitMessage(ctx, msg)
	}

	retryErr := c.retryHandle(ctx, msg)
	if retryErr == nil {
		return c.commitMessage(ctx, msg)
	}

	c.logger.Error("message retries exhausted, sending to dlq",
		slog.String("topic", msg.Topic),
		slog.Int("partition", msg.Partition),
		slog.Int64("offset", msg.Offset),
		slog.String("error", retryErr.Error()),
	)

	if dlqErr := c.dlq.Publish(ctx, msg, retryErr); dlqErr != nil {
		return fmt.Errorf("publish to dlq after retry: %w", dlqErr)
	}

	return c.commitMessage(ctx, msg)
}
