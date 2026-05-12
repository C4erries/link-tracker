package kafkain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/segmentio/kafka-go"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

func (c *Consumer) handleMessage(ctx context.Context, msg *kafka.Message) error {
	if msg == nil {
		return ErrKafkaMessageNil
	}

	event, err := c.decoder.Decode(ctx, msg.Value)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrEventUnmarshalFailed, err)
	}

	event.Normalize()

	if validateErr := event.Validate(); validateErr != nil {
		return fmt.Errorf("%w: %w", ErrEventValidationFailed, validateErr)
	}

	cmd := contracts.EventToNotifyLinkUpdateCommand(event)

	if handleErr := c.usecase.Handle(ctx, cmd); handleErr != nil {
		return fmt.Errorf("handle notify link update: %w", handleErr)
	}

	return nil
}

func (c *Consumer) ProcessMessage(ctx context.Context, msg *kafka.Message) error {
	if msg == nil {
		return ErrKafkaMessageNil
	}

	err := c.handleMessage(ctx, msg)
	if err == nil {
		return c.commitMessage(ctx, msg)
	}

	if isPermanentMessageError(err) {
		c.logger.Error("message is permanent failed, sending to dlq",
			slog.String("topic", msg.Topic),
			slog.Int("partition", msg.Partition),
			slog.Int64("offset", msg.Offset),
			slog.String("error", err.Error()),
		)

		if dlqErr := c.dlqPublisher.Publish(ctx, msg, err); dlqErr != nil {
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

	if dlqErr := c.dlqPublisher.Publish(ctx, msg, retryErr); dlqErr != nil {
		return fmt.Errorf("publish to dlq after retry: %w", dlqErr)
	}

	return c.commitMessage(ctx, msg)
}

func isPermanentMessageError(err error) bool {
	return errors.Is(err, ErrEventUnmarshalFailed) ||
		errors.Is(err, ErrEventValidationFailed) ||
		errors.Is(err, ErrKafkaMessageNil)
}
