package avro

import (
	"context"
	"fmt"
	"strings"

	"github.com/linkedin/goavro/v2"

	avroschema "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/api/avro"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

type RawUpdateSerDe struct {
	registry     *SchemaRegistryClient
	writerCodec  *goavro.Codec
	writerSchema string
}

func NewRawUpdateSerDe(registry *SchemaRegistryClient) (*RawUpdateSerDe, error) {
	if registry == nil {
		return nil, ErrSchemaRegistryURLRequired
	}

	schema := strings.TrimSpace(avroschema.RawLinkUpdateEventSchema)
	if schema == "" {
		return nil, ErrSchemaRegistrySchemaRequired
	}

	writerCodec, err := goavro.NewCodec(schema)
	if err != nil {
		return nil, fmt.Errorf("build raw update writer codec: %w", err)
	}

	return &RawUpdateSerDe{
		registry:     registry,
		writerCodec:  writerCodec,
		writerSchema: schema,
	}, nil
}

func (s *RawUpdateSerDe) Encode(ctx context.Context, topic string, event contracts.RawLinkUpdateEvent) ([]byte, error) {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return nil, ErrTopicRequired
	}

	if len(event.TgChatIDs) == 0 {
		return nil, ErrAvroChatIDsRequired
	}

	subject := topic + "-value"

	if err := s.registry.EnsureCompatibility(ctx, subject, "FORWARD"); err != nil {
		return nil, fmt.Errorf("ensure forward compatibility for topic=%s: %w", topic, err)
	}

	schemaID, err := s.registry.RegisterSchema(ctx, subject, s.writerSchema)
	if err != nil {
		return nil, fmt.Errorf("register avro schema for topic=%s: %w", topic, err)
	}

	native := map[string]any{
		"linkId":      event.LinkID,
		"linkUrl":     event.LinkURL,
		"description": event.Description,
		"title":       event.Title,
		"author":      event.Author,
		"created_at":  event.CreatedAt,
		"kind":        event.Kind,
		"source":      event.Source,
		"tgChatIds":   event.TgChatIDs,
	}

	avroPayload, err := s.writerCodec.BinaryFromNative(nil, native)
	if err != nil {
		return nil, fmt.Errorf("encode raw link update event to avro: %w", err)
	}

	return wrapConfluentPayload(schemaID, avroPayload), nil
}

func (s *RawUpdateSerDe) Decode(ctx context.Context, payload []byte) (contracts.RawLinkUpdateEvent, error) {
	schemaID, avroPayload, err := unwrapConfluentPayload(payload)
	if err != nil {
		return contracts.RawLinkUpdateEvent{}, err
	}

	codec, err := s.registry.CodecByID(ctx, schemaID)
	if err != nil {
		return contracts.RawLinkUpdateEvent{}, fmt.Errorf("load avro schema by id=%d: %w", schemaID, err)
	}

	native, _, err := codec.NativeFromBinary(avroPayload)
	if err != nil {
		return contracts.RawLinkUpdateEvent{}, fmt.Errorf("decode avro payload: %w", err)
	}

	return rawLinkUpdateEventFromNative(native)
}

func rawLinkUpdateEventFromNative(native any) (contracts.RawLinkUpdateEvent, error) {
	record, ok := native.(map[string]any)
	if !ok {
		return contracts.RawLinkUpdateEvent{}, ErrAvroRecordTypeInvalid
	}

	linkID, err := requiredInt64(record, "linkId")
	if err != nil {
		return contracts.RawLinkUpdateEvent{}, err
	}

	linkURL, err := requiredString(record, "linkUrl")
	if err != nil {
		return contracts.RawLinkUpdateEvent{}, err
	}

	description, err := requiredString(record, "description")
	if err != nil {
		return contracts.RawLinkUpdateEvent{}, err
	}

	author, err := requiredString(record, "author")
	if err != nil {
		return contracts.RawLinkUpdateEvent{}, err
	}

	chatIDs, err := requiredInt64Slice(record, "tgChatIds")
	if err != nil {
		return contracts.RawLinkUpdateEvent{}, err
	}

	return contracts.RawLinkUpdateEvent{
		LinkID:      linkID,
		LinkURL:     linkURL,
		Description: description,
		Title:       optionalString(record, "title"),
		Author:      author,
		CreatedAt:   optionalString(record, "created_at"),
		Kind:        optionalString(record, "kind"),
		Source:      optionalString(record, "source"),
		TgChatIDs:   chatIDs,
	}, nil
}
