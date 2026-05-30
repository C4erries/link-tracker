package avro

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/linkedin/goavro/v2"

	avroschema "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/api/avro"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

var (
	ErrAvroPriorityInvalid = errors.New("avro processed update priority must be LOW, MEDIUM or HIGH")
)

var validPriorities = map[string]struct{}{
	"LOW":    {},
	"MEDIUM": {},
	"HIGH":   {},
}

type ProcessedUpdateSerDe struct {
	registry     *SchemaRegistryClient
	writerCodec  *goavro.Codec
	writerSchema string
}

func NewProcessedUpdateSerDe(registry *SchemaRegistryClient) (*ProcessedUpdateSerDe, error) {
	if registry == nil {
		return nil, ErrSchemaRegistryURLRequired
	}

	schema := strings.TrimSpace(avroschema.ProcessedLinkUpdateEventSchema)
	if schema == "" {
		return nil, ErrSchemaRegistrySchemaRequired
	}

	writerCodec, err := goavro.NewCodec(schema)
	if err != nil {
		return nil, fmt.Errorf("build processed update writer codec: %w", err)
	}

	return &ProcessedUpdateSerDe{
		registry:     registry,
		writerCodec:  writerCodec,
		writerSchema: schema,
	}, nil
}

func (s *ProcessedUpdateSerDe) Encode(ctx context.Context, topic string, event contracts.ProcessedLinkUpdateEvent) ([]byte, error) {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return nil, ErrTopicRequired
	}

	if len(event.TgChatIDs) == 0 {
		return nil, ErrAvroChatIDsRequired
	}

	priority := event.Priority
	if priority == "" {
		priority = "MEDIUM"
	}

	if _, ok := validPriorities[priority]; !ok {
		return nil, fmt.Errorf("%w: %q", ErrAvroPriorityInvalid, priority)
	}

	subject := topic + "-value"

	if err := s.registry.EnsureCompatibility(ctx, subject, "FORWARD"); err != nil {
		return nil, fmt.Errorf("ensure forward compatibility for topic=%s: %w", topic, err)
	}

	schemaID, err := s.registry.RegisterSchema(ctx, subject, s.writerSchema)
	if err != nil {
		return nil, fmt.Errorf("register avro schema for topic=%s: %w", topic, err)
	}

	count := event.Count
	if count < 1 {
		count = 1
	}

	native := map[string]any{
		"linkId":      event.LinkID,
		"description": event.Description,
		"title":       event.Title,
		"tgChatIds":   event.TgChatIDs,
		"priority":    priority,
		"author":      event.Author,
		"created_at":  event.CreatedAt,
		"link_url":    event.LinkURL,
		"kind":        event.Kind,
		"source":      event.Source,
		"count":       int32(count),
	}

	avroPayload, err := s.writerCodec.BinaryFromNative(nil, native)
	if err != nil {
		return nil, fmt.Errorf("encode processed link update event to avro: %w", err)
	}

	return wrapConfluentPayload(schemaID, avroPayload), nil
}

func (s *ProcessedUpdateSerDe) Decode(ctx context.Context, payload []byte) (contracts.ProcessedLinkUpdateEvent, error) {
	schemaID, avroPayload, err := unwrapConfluentPayload(payload)
	if err != nil {
		return contracts.ProcessedLinkUpdateEvent{}, err
	}

	codec, err := s.registry.CodecByID(ctx, schemaID)
	if err != nil {
		return contracts.ProcessedLinkUpdateEvent{}, fmt.Errorf("load avro schema by id=%d: %w", schemaID, err)
	}

	native, _, err := codec.NativeFromBinary(avroPayload)
	if err != nil {
		return contracts.ProcessedLinkUpdateEvent{}, fmt.Errorf("decode avro payload: %w", err)
	}

	return processedLinkUpdateEventFromNative(native)
}

func processedLinkUpdateEventFromNative(native any) (contracts.ProcessedLinkUpdateEvent, error) {
	record, ok := native.(map[string]any)
	if !ok {
		return contracts.ProcessedLinkUpdateEvent{}, ErrAvroRecordTypeInvalid
	}

	linkID, err := requiredInt64(record, "linkId")
	if err != nil {
		return contracts.ProcessedLinkUpdateEvent{}, err
	}

	description, err := requiredString(record, "description")
	if err != nil {
		return contracts.ProcessedLinkUpdateEvent{}, err
	}

	chatIDs, err := requiredInt64Slice(record, "tgChatIds")
	if err != nil {
		return contracts.ProcessedLinkUpdateEvent{}, err
	}

	priority, err := requiredString(record, "priority")
	if err != nil {
		return contracts.ProcessedLinkUpdateEvent{}, err
	}

	if _, valid := validPriorities[priority]; !valid {
		return contracts.ProcessedLinkUpdateEvent{}, fmt.Errorf("%w: %q", ErrAvroPriorityInvalid, priority)
	}

	count := 1
	if v, exists := record["count"]; exists {
		if n, isInt := v.(int32); isInt && n >= 1 {
			count = int(n)
		}
	}

	return contracts.ProcessedLinkUpdateEvent{
		LinkID:      linkID,
		Description: description,
		Title:       optionalString(record, "title"),
		TgChatIDs:   chatIDs,
		Priority:    priority,
		Author:      optionalString(record, "author"),
		CreatedAt:   optionalString(record, "created_at"),
		LinkURL:     optionalString(record, "link_url"),
		Kind:        optionalString(record, "kind"),
		Source:      optionalString(record, "source"),
		Count:       count,
	}, nil
}
