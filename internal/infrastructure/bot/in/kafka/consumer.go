package kafkain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
)

var (
	ErrKafkaMessageNil       = errors.New("kafka message is nil")
	ErrEventUnmarshalFailed  = errors.New("event unmarshal failed")
	ErrEventValidationFailed = errors.New("event validation failed")
)

type NotifyLinkUpdateUseCase interface {
	Handle(ctx context.Context, cmd command.NotifyLinkUpdateCommand) error
}

type MessageCommitter interface {
	CommitMessages(ctx context.Context, msgs ...kafka.Message) error
}

type EventDecoder interface {
	Decode(ctx context.Context, payload []byte) (contracts.LinkUpdateEvent, error)
}

type Consumer struct {
	logger       *slog.Logger
	reader       *kafka.Reader
	committer    MessageCommitter
	usecase      NotifyLinkUpdateUseCase
	dlqPublisher DLQPublisher
	decoder      EventDecoder
	retryPolicy  RetryPolicy
}

func NewConsumer(
	cfg *config.NotificationsKafkaConfig,
	logger *slog.Logger,
	usecase NotifyLinkUpdateUseCase,
) (*Consumer, error) {
	if cfg == nil {
		return nil, errors.New("kafka config is nil")
	}

	if logger == nil {
		return nil, errors.New("logger is nil")
	}

	if usecase == nil {
		return nil, errors.New("notify link update use case required")
	}

	dlqPublisher, err := NewDLQPublisher(cfg.Brokers, cfg.DLQTopic)
	if err != nil {
		return nil, fmt.Errorf("create dlq publisher: %w", err)
	}

	retryPolicy := RetryPolicy{
		MaxAttempts:    cfg.RetryAttempts,
		InitialBackoff: time.Duration(cfg.InitialBackoffMs) * time.Millisecond,
		MaxBackoff:     time.Duration(cfg.MaxBackoffMs) * time.Millisecond,
	}

	registryClient, err := contractsavro.NewSchemaRegistryClient(
		cfg.SchemaRegistryURL,
		time.Duration(cfg.DialTimeoutSec)*time.Second,
	)
	if err != nil {
		return nil, fmt.Errorf("create schema registry client: %w", err)
	}

	eventCodec, err := contractsavro.NewLinkUpdateSerDe(registryClient)
	if err != nil {
		return nil, fmt.Errorf("create link update avro codec: %w", err)
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers: cfg.Brokers,
		GroupID: cfg.GroupID,
		Topic:   cfg.Topic,
		Dialer: &kafka.Dialer{
			ClientID: cfg.ClientID,
			Timeout:  time.Duration(cfg.DialTimeoutSec) * time.Second,
		},
		MaxWait:        time.Duration(cfg.MaxWaitMs) * time.Millisecond,
		CommitInterval: time.Duration(cfg.CommitIntervalMs) * time.Millisecond,
	})

	return NewConsumerWithDependencies(
		logger,
		reader,
		reader,
		usecase,
		dlqPublisher,
		eventCodec,
		retryPolicy,
	)
}

func NewConsumerWithDependencies(
	logger *slog.Logger,
	reader *kafka.Reader,
	committer MessageCommitter,
	usecase NotifyLinkUpdateUseCase,
	dlqPublisher DLQPublisher,
	decoder EventDecoder,
	retryPolicy RetryPolicy,
) (*Consumer, error) {
	if logger == nil {
		return nil, errors.New("logger is nil")
	}

	if committer == nil {
		return nil, errors.New("kafka committer is nil")
	}

	if usecase == nil {
		return nil, errors.New("notify link update use case required")
	}

	if dlqPublisher == nil {
		return nil, errors.New("dlq publisher is nil")
	}

	if decoder == nil {
		return nil, errors.New("event decoder is nil")
	}

	return &Consumer{
		logger:       logger,
		reader:       reader,
		committer:    committer,
		usecase:      usecase,
		dlqPublisher: dlqPublisher,
		decoder:      decoder,
		retryPolicy:  retryPolicy,
	}, nil
}

func (c *Consumer) Close() error {
	if c == nil {
		return nil
	}

	var closeErr error

	if c.reader != nil {
		if err := c.reader.Close(); err != nil {
			closeErr = errors.Join(closeErr, err)
		}
	}

	if c.dlqPublisher != nil {
		if err := c.dlqPublisher.Close(); err != nil {
			closeErr = errors.Join(closeErr, err)
		}
	}

	return closeErr
}

func (c *Consumer) Run(ctx context.Context) error {
	if c == nil {
		return errors.New("consumer is nil")
	}

	if c.reader == nil {
		return errors.New("kafka reader is nil")
	}

	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}

			return fmt.Errorf("fetch message: %w", err)
		}

		if processErr := c.ProcessMessage(ctx, &msg); processErr != nil {
			return fmt.Errorf("process message: %w", processErr)
		}
	}
}

func (c *Consumer) commitMessage(ctx context.Context, msg *kafka.Message) error {
	if msg == nil {
		return ErrKafkaMessageNil
	}

	if c.committer == nil {
		return errors.New("kafka committer is nil")
	}

	if err := c.committer.CommitMessages(ctx, *msg); err != nil {
		return fmt.Errorf(
			"commit message topic=%s partition=%d offset=%d: %w",
			msg.Topic,
			msg.Partition,
			msg.Offset,
			err,
		)
	}

	return nil
}
