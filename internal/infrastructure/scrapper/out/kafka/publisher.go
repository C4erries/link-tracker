package kafkaoutbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
)

var ErrKafkaConfigNil = errors.New("kafka config is nil")

type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

type TopicResolver interface {
	Resolve(eventType contracts.EventType) (topic string, err error)
}

type Publisher struct {
	writer        messageWriter
	topicResolver TopicResolver
	eventCodec    *contractsavro.LinkUpdateSerDe
}

func NewPublisher(cfg *config.BotKafkaConfig) (*Publisher, error) {
	if cfg == nil {
		return nil, ErrKafkaConfigNil
	}

	requiredAcks, err := requiredAcksFromConfig(cfg.RequiredAcks)
	if err != nil {
		return nil, err
	}

	topicResolver, err := contracts.NewTopicResolver(cfg.EventTopics)
	if err != nil {
		return nil, fmt.Errorf("create topic resolver: %w", err)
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

	return &Publisher{
		writer:        writer,
		topicResolver: topicResolver,
		eventCodec:    eventCodec,
	}, nil
}

func (p *Publisher) PublishBatch(ctx context.Context, events []*contracts.OutboxEvent) error {
	if len(events) == 0 {
		return nil
	}

	messages := make([]kafka.Message, 0, len(events))
	for _, event := range events {
		message, err := p.messageFromEvent(ctx, event)
		if err != nil {
			return err
		}

		messages = append(messages, message)
	}

	if err := p.writer.WriteMessages(ctx, messages...); err != nil {
		return fmt.Errorf("write outbox events to kafka: %w", err)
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

func (p *Publisher) messageFromEvent(ctx context.Context, event *contracts.OutboxEvent) (kafka.Message, error) {
	topic, err := p.topicResolver.Resolve(event.EventType)
	if err != nil {
		return kafka.Message{}, fmt.Errorf("resolve kafka topic: %w", err)
	}

	payload, err := p.kafkaPayload(ctx, topic, event)
	if err != nil {
		return kafka.Message{}, err
	}

	message := kafka.Message{
		Topic: topic,
		Value: payload,
		Headers: []kafka.Header{
			{
				Key:   "event-type",
				Value: []byte(event.EventType.String()),
			},
		},
	}

	if event.PartitionKey != nil {
		message.Key = []byte(*event.PartitionKey)
	}

	if event.DedupKey != nil {
		message.Headers = append(message.Headers, kafka.Header{
			Key:   "dedup-key",
			Value: []byte(*event.DedupKey),
		})
	}

	if len(event.Headers) > 0 {
		message.Headers = append(message.Headers, kafka.Header{
			Key:   "headers",
			Value: event.Headers,
		})
	}

	return message, nil
}

func (p *Publisher) kafkaPayload(ctx context.Context, topic string, event *contracts.OutboxEvent) ([]byte, error) {
	switch event.EventType {
	case contracts.LinkUpdateEventType:
		var updateEvent contracts.LinkUpdateEvent
		if err := json.Unmarshal(event.Payload, &updateEvent); err != nil {
			return nil, fmt.Errorf("unmarshal link update outbox payload: %w", err)
		}

		updateEvent.Normalize()

		if err := updateEvent.Validate(); err != nil {
			return nil, fmt.Errorf("validate link update outbox payload: %w", err)
		}

		payload, err := p.eventCodec.Encode(ctx, topic, updateEvent)
		if err != nil {
			return nil, fmt.Errorf("encode link update outbox payload to avro: %w", err)
		}

		return payload, nil
	default:
		return nil, fmt.Errorf("unsupported outbox event type for kafka publish: %s", event.EventType)
	}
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
