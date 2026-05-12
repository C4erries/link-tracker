package botkafka

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
)

type Sender struct {
	writer      messageWriter
	topic       string
	eventEncode *contractsavro.LinkUpdateSerDe
}

type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

func NewSender(cfg *config.BotKafkaConfig) (*Sender, error) {
	if cfg == nil {
		return nil, errors.New("kafka config is nil")
	}

	requiredAcks, err := requiredAcksFromConfig(cfg.RequiredAcks)
	if err != nil {
		return nil, err
	}

	topicResolver, err := contracts.NewTopicResolver(cfg.EventTopics)
	if err != nil {
		return nil, fmt.Errorf("create topic resolver: %w", err)
	}

	topic, err := topicResolver.Resolve(contracts.LinkUpdateEventType)
	if err != nil {
		return nil, fmt.Errorf("resolve link update topic: %w", err)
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

	eventCodec, err := contractsavro.NewLinkUpdateSerDe(registryClient)
	if err != nil {
		return nil, fmt.Errorf("create link update avro codec: %w", err)
	}

	return &Sender{
		writer:      writer,
		topic:       topic,
		eventEncode: eventCodec,
	}, nil
}

func (s *Sender) Close() error {
	if s.writer == nil {
		return nil
	}

	if err := s.writer.Close(); err != nil {
		return fmt.Errorf("close kafka writer: %w", err)
	}

	return nil
}

func (s *Sender) SendLinkUpdate(ctx context.Context, update ports.LinkUpdate) error {
	updateEvent := contracts.LinkUpdateToEvent(update)
	updateEvent.Normalize()

	if err := updateEvent.Validate(); err != nil {
		return fmt.Errorf("update event validation: %w", err)
	}

	payload, err := s.eventEncode.Encode(ctx, s.topic, updateEvent)
	if err != nil {
		return fmt.Errorf("encode update event to avro: %w", err)
	}

	key := strconv.FormatInt(updateEvent.LinkID, 10)
	if writeErr := s.writer.WriteMessages(ctx, kafka.Message{
		Topic: s.topic,
		Key:   []byte(key),
		Value: payload,
	}); writeErr != nil {
		return fmt.Errorf("write link update event to kafka: %w", writeErr)
	}

	return nil
}

func requiredAcksFromConfig(value string) (kafka.RequiredAcks, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case config.KafkaRequiredAcksOne:
		return kafka.RequireOne, nil
	case config.KafkaRequiredAcksAll:
		return kafka.RequireAll, nil
	default:
		return kafka.RequireOne, fmt.Errorf("unsupported kafka required_acks: %s", value)
	}
}
