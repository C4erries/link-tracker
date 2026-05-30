package kafkaout

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
)

var ErrKafkaOutConfigNil = errors.New("kafka out config is nil")

type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

type Publisher struct {
	writer messageWriter
	topic  string
	serde  *contractsavro.ProcessedUpdateSerDe
}

func NewPublisher(cfg *config.KafkaOutConfig) (*Publisher, error) {
	if cfg == nil {
		return nil, ErrKafkaOutConfigNil
	}

	requiredAcks, err := requiredAcksFromConfig(cfg.RequiredAcks)
	if err != nil {
		return nil, err
	}

	writer := &kafka.Writer{
		Addr:     kafka.TCP(cfg.Brokers...),
		Balancer: &kafka.Hash{},
		Transport: &kafka.Transport{
			ClientID:    cfg.ClientID,
			DialTimeout: time.Duration(cfg.DialTimeoutSec) * time.Second,
		},
		WriteTimeout: time.Duration(cfg.WriteTimeoutSec) * time.Second,
		BatchTimeout: time.Duration(cfg.BatchTimeoutMs) * time.Millisecond,
		RequiredAcks: requiredAcks,
		Async:        false,
	}

	registryClient, err := contractsavro.NewSchemaRegistryClient(
		cfg.SchemaRegistryURL,
		time.Duration(cfg.DialTimeoutSec)*time.Second,
	)
	if err != nil {
		return nil, fmt.Errorf("create schema registry client: %w", err)
	}

	serde, err := contractsavro.NewProcessedUpdateSerDe(registryClient)
	if err != nil {
		return nil, fmt.Errorf("create processed update avro serde: %w", err)
	}

	return &Publisher{
		writer: writer,
		topic:  cfg.Topic,
		serde:  serde,
	}, nil
}

func NewPublisherWithWriter(writer messageWriter, topic string, serde *contractsavro.ProcessedUpdateSerDe) *Publisher {
	return &Publisher{
		writer: writer,
		topic:  topic,
		serde:  serde,
	}
}

func (p *Publisher) Publish(ctx context.Context, update ports.ProcessedUpdate) error {
	event := contracts.ProcessedLinkUpdateEvent{
		LinkID:      update.LinkID,
		Description: update.Description,
		Title:       update.Title,
		TgChatIDs:   update.TgChatIDs,
		Priority:    string(update.Priority),
		Author:      update.Author,
		CreatedAt:   update.CreatedAt,
		LinkURL:     update.LinkURL,
		Kind:        update.Kind,
		Source:      update.Source,
		Count:       update.Count,
	}

	payload, err := p.serde.Encode(ctx, p.topic, event)
	if err != nil {
		return fmt.Errorf("encode processed update event to avro: %w", err)
	}

	key := strconv.FormatInt(update.LinkID, 10)
	if err = p.writer.WriteMessages(ctx, kafka.Message{
		Topic: p.topic,
		Key:   []byte(key),
		Value: payload,
	}); err != nil {
		return fmt.Errorf("write processed update event to kafka: %w", err)
	}

	return nil
}

func (p *Publisher) Close() error {
	if p.writer == nil {
		return nil
	}

	if err := p.writer.Close(); err != nil {
		return fmt.Errorf("close kafka writer: %w", err)
	}

	return nil
}

func requiredAcksFromConfig(value string) (kafka.RequiredAcks, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "none":
		return kafka.RequireNone, nil
	case "one":
		return kafka.RequireOne, nil
	case "all":
		return kafka.RequireAll, nil
	default:
		return kafka.RequireOne, fmt.Errorf("unsupported kafka required_acks: %q; must be one of \"none\", \"one\", \"all\"", value)
	}
}
