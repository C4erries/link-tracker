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
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/kafkaconsumer"
)

var (
	ErrKafkaMessageNil       = kafkaconsumer.ErrKafkaMessageNil
	ErrEventUnmarshalFailed  = kafkaconsumer.ErrEventUnmarshalFailed
	ErrEventValidationFailed = kafkaconsumer.ErrEventValidationFailed
)

type (
	RetryPolicy      = kafkaconsumer.RetryPolicy
	MessageCommitter = kafkaconsumer.MessageCommitter
	DLQPublisher     = kafkaconsumer.DLQPublisher
	Consumer         = kafkaconsumer.Consumer[contracts.LinkUpdateEvent]
)

type NotifyLinkUpdateUseCase interface {
	Handle(ctx context.Context, cmd command.NotifyLinkUpdateCommand) error
}

type EventDecoder interface {
	Decode(ctx context.Context, payload []byte) (contracts.LinkUpdateEvent, error)
}

type linkUpdateDecoder struct {
	inner EventDecoder
}

func (d linkUpdateDecoder) Decode(ctx context.Context, payload []byte) (contracts.LinkUpdateEvent, error) {
	event, err := d.inner.Decode(ctx, payload)
	if err != nil {
		return contracts.LinkUpdateEvent{}, fmt.Errorf("decode link update event: %w", err)
	}

	event.Normalize()

	return event, nil
}

type linkUpdateValidator struct{}

func (linkUpdateValidator) Validate(event contracts.LinkUpdateEvent) error {
	if err := event.Validate(); err != nil {
		return fmt.Errorf("validate link update event: %w", err)
	}

	return nil
}

type notifyHandler struct {
	usecase NotifyLinkUpdateUseCase
}

func (h notifyHandler) Handle(ctx context.Context, event contracts.LinkUpdateEvent) error {
	if err := h.usecase.Handle(ctx, contracts.EventToNotifyLinkUpdateCommand(event)); err != nil {
		return fmt.Errorf("notify link update: %w", err)
	}

	return nil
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

	consumer, err := kafkaconsumer.New(
		kafkaconsumer.Config{
			Brokers:        cfg.Brokers,
			Topic:          cfg.Topic,
			GroupID:        cfg.GroupID,
			ClientID:       cfg.ClientID,
			DialTimeout:    time.Duration(cfg.DialTimeoutSec) * time.Second,
			MaxWait:        time.Duration(cfg.MaxWaitMs) * time.Millisecond,
			CommitInterval: time.Duration(cfg.CommitIntervalMs) * time.Millisecond,
			DLQTopic:       cfg.DLQTopic,
			RetryPolicy: RetryPolicy{
				MaxAttempts:    cfg.RetryAttempts,
				InitialBackoff: time.Duration(cfg.InitialBackoffMs) * time.Millisecond,
				MaxBackoff:     time.Duration(cfg.MaxBackoffMs) * time.Millisecond,
			},
		},
		kafkaconsumer.Deps[contracts.LinkUpdateEvent]{
			Logger:    logger,
			Decoder:   linkUpdateDecoder{inner: eventCodec},
			Validator: linkUpdateValidator{},
			Handler:   notifyHandler{usecase: usecase},
		},
	)
	if err != nil {
		return nil, fmt.Errorf("create link update consumer: %w", err)
	}

	return consumer, nil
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
	if usecase == nil {
		return nil, errors.New("notify link update use case required")
	}

	if decoder == nil {
		return nil, errors.New("event decoder is nil")
	}

	consumer, err := kafkaconsumer.NewWithDependencies(
		kafkaconsumer.DependencyOverrides[contracts.LinkUpdateEvent]{
			Logger:      logger,
			Reader:      reader,
			Committer:   committer,
			Decoder:     linkUpdateDecoder{inner: decoder},
			Validator:   linkUpdateValidator{},
			Handler:     notifyHandler{usecase: usecase},
			DLQ:         dlqPublisher,
			RetryPolicy: retryPolicy,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("create link update consumer: %w", err)
	}

	return consumer, nil
}

func NewDLQPublisher(brokers []string, topic string) (*kafkaconsumer.KafkaDLQPublisher, error) {
	publisher, err := kafkaconsumer.NewDLQPublisher(brokers, topic)
	if err != nil {
		return nil, fmt.Errorf("create dlq publisher: %w", err)
	}

	return publisher, nil
}
