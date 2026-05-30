package kafkain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/kafkaconsumer"
)

type ProcessRawUpdateUseCase interface {
	Handle(ctx context.Context, update command.RawLinkUpdate) error
}

type rawUpdateDecoder struct {
	inner *contractsavro.RawUpdateSerDe
}

func (d rawUpdateDecoder) Decode(ctx context.Context, payload []byte) (contracts.RawLinkUpdateEvent, error) {
	event, err := d.inner.Decode(ctx, payload)
	if err != nil {
		return contracts.RawLinkUpdateEvent{}, fmt.Errorf("decode raw link update event: %w", err)
	}

	event.LinkURL = strings.TrimSpace(event.LinkURL)
	event.Description = strings.TrimSpace(event.Description)
	event.Author = strings.TrimSpace(event.Author)

	return event, nil
}

type rawUpdateValidator struct{}

func (rawUpdateValidator) Validate(event contracts.RawLinkUpdateEvent) error {
	if len(event.TgChatIDs) == 0 {
		return errors.New("raw link update: tgChatIds is required")
	}

	return nil
}

type rawUpdateHandler struct {
	usecase ProcessRawUpdateUseCase
}

func (h rawUpdateHandler) Handle(ctx context.Context, event contracts.RawLinkUpdateEvent) error {
	if err := h.usecase.Handle(ctx, command.RawLinkUpdate{
		LinkID:      event.LinkID,
		URL:         event.LinkURL,
		Description: event.Description,
		Title:       event.Title,
		Author:      event.Author,
		CreatedAt:   event.CreatedAt,
		Kind:        event.Kind,
		Source:      event.Source,
		TgChatIDs:   event.TgChatIDs,
	}); err != nil {
		return fmt.Errorf("process raw update: %w", err)
	}

	return nil
}

func NewConsumer(
	cfg *config.KafkaInConfig,
	logger *slog.Logger,
	usecase ProcessRawUpdateUseCase,
) (*kafkaconsumer.Consumer[contracts.RawLinkUpdateEvent], error) {
	if cfg == nil {
		return nil, errors.New("kafka in config is nil")
	}

	if logger == nil {
		return nil, errors.New("logger is nil")
	}

	if usecase == nil {
		return nil, errors.New("process raw update use case is required")
	}

	registryClient, err := contractsavro.NewSchemaRegistryClient(
		cfg.SchemaRegistryURL,
		time.Duration(cfg.DialTimeoutSec)*time.Second,
	)
	if err != nil {
		return nil, fmt.Errorf("create schema registry client: %w", err)
	}

	serde, err := contractsavro.NewRawUpdateSerDe(registryClient)
	if err != nil {
		return nil, fmt.Errorf("create raw update avro serde: %w", err)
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
			RetryPolicy: kafkaconsumer.RetryPolicy{
				MaxAttempts:    cfg.RetryAttempts,
				InitialBackoff: time.Duration(cfg.InitialBackoffMs) * time.Millisecond,
				MaxBackoff:     time.Duration(cfg.MaxBackoffMs) * time.Millisecond,
			},
		},
		kafkaconsumer.Deps[contracts.RawLinkUpdateEvent]{
			Logger:    logger,
			Decoder:   rawUpdateDecoder{inner: serde},
			Validator: rawUpdateValidator{},
			Handler:   rawUpdateHandler{usecase: usecase},
		},
	)
	if err != nil {
		return nil, fmt.Errorf("create raw update consumer: %w", err)
	}

	return consumer, nil
}
