package avro

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/linkedin/goavro/v2"

	avroschema "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/api/avro"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

const (
	confluentMagicByte     = byte(0)
	confluentHeaderLen int = 5
)

var (
	ErrTopicRequired            = errors.New("topic is required")
	ErrWirePayloadTooShort      = errors.New("confluent payload is too short")
	ErrUnsupportedWireFormat    = errors.New("unsupported confluent wire format")
	ErrAvroChatIDsRequired      = errors.New("avro link update tgChatIds is required")
	ErrAvroRecordTypeInvalid    = errors.New("avro payload must be a record")
	ErrAvroFieldTypeInvalid     = errors.New("avro payload field has invalid type")
	ErrAvroFieldMissing         = errors.New("avro payload field is missing")
	ErrAvroFieldListTypeInvalid = errors.New("avro payload list field has invalid type")
)

type LinkUpdateSerDe struct {
	registry     *SchemaRegistryClient
	writerCodec  *goavro.Codec
	writerSchema string
}

func NewLinkUpdateSerDe(registry *SchemaRegistryClient) (*LinkUpdateSerDe, error) {
	if registry == nil {
		return nil, ErrSchemaRegistryURLRequired
	}

	schema := strings.TrimSpace(avroschema.LinkUpdateEventSchema)
	if schema == "" {
		return nil, ErrSchemaRegistrySchemaRequired
	}

	writerCodec, err := goavro.NewCodec(schema)
	if err != nil {
		return nil, fmt.Errorf("build writer codec: %w", err)
	}

	return &LinkUpdateSerDe{
		registry:     registry,
		writerCodec:  writerCodec,
		writerSchema: schema,
	}, nil
}

func (s *LinkUpdateSerDe) Encode(ctx context.Context, topic string, event contracts.LinkUpdateEvent) ([]byte, error) {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return nil, ErrTopicRequired
	}

	if len(event.TgChatIDs) == 0 {
		return nil, ErrAvroChatIDsRequired
	}

	subject := topic + "-value"

	schemaID, err := s.registry.RegisterSchema(ctx, subject, s.writerSchema)
	if err != nil {
		return nil, fmt.Errorf("register avro schema for topic=%s: %w", topic, err)
	}

	native := map[string]any{
		"linkId":    event.LinkID,
		"linkUrl":   event.LinkURL,
		"message":   event.Message,
		"tgChatIds": event.TgChatIDs,
	}

	avroPayload, err := s.writerCodec.BinaryFromNative(nil, native)
	if err != nil {
		return nil, fmt.Errorf("encode link update event to avro: %w", err)
	}

	return wrapConfluentPayload(schemaID, avroPayload), nil
}

func (s *LinkUpdateSerDe) Decode(ctx context.Context, payload []byte) (contracts.LinkUpdateEvent, error) {
	schemaID, avroPayload, err := unwrapConfluentPayload(payload)
	if err != nil {
		return contracts.LinkUpdateEvent{}, err
	}

	codec, err := s.registry.CodecByID(ctx, schemaID)
	if err != nil {
		return contracts.LinkUpdateEvent{}, fmt.Errorf("load avro schema by id=%d: %w", schemaID, err)
	}

	native, _, err := codec.NativeFromBinary(avroPayload)
	if err != nil {
		return contracts.LinkUpdateEvent{}, fmt.Errorf("decode avro payload: %w", err)
	}

	event, err := linkUpdateEventFromNative(native)
	if err != nil {
		return contracts.LinkUpdateEvent{}, err
	}

	return event, nil
}

func wrapConfluentPayload(schemaID uint32, payload []byte) []byte {
	wirePayload := make([]byte, confluentHeaderLen+len(payload))
	wirePayload[0] = confluentMagicByte
	binary.BigEndian.PutUint32(wirePayload[1:confluentHeaderLen], schemaID)
	copy(wirePayload[confluentHeaderLen:], payload)

	return wirePayload
}

func unwrapConfluentPayload(payload []byte) (uint32, []byte, error) {
	if len(payload) < confluentHeaderLen {
		return 0, nil, ErrWirePayloadTooShort
	}

	if payload[0] != confluentMagicByte {
		return 0, nil, ErrUnsupportedWireFormat
	}

	schemaID := binary.BigEndian.Uint32(payload[1:confluentHeaderLen])
	if schemaID == 0 {
		return 0, nil, ErrSchemaRegistrySchemaIDBad
	}

	return schemaID, payload[confluentHeaderLen:], nil
}

func linkUpdateEventFromNative(native any) (contracts.LinkUpdateEvent, error) {
	record, ok := native.(map[string]any)
	if !ok {
		return contracts.LinkUpdateEvent{}, ErrAvroRecordTypeInvalid
	}

	linkID, err := requiredInt64(record, "linkId")
	if err != nil {
		return contracts.LinkUpdateEvent{}, err
	}

	linkURL, err := requiredString(record, "linkUrl")
	if err != nil {
		return contracts.LinkUpdateEvent{}, err
	}

	message, err := requiredString(record, "message")
	if err != nil {
		return contracts.LinkUpdateEvent{}, err
	}

	chatIDs, err := requiredInt64Slice(record, "tgChatIds")
	if err != nil {
		return contracts.LinkUpdateEvent{}, err
	}

	return contracts.LinkUpdateEvent{
		LinkID:    linkID,
		LinkURL:   linkURL,
		Message:   message,
		TgChatIDs: chatIDs,
	}, nil
}

func optionalString(record map[string]any, field string) string {
	v, ok := record[field]
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}

func requiredInt64(record map[string]any, field string) (int64, error) {
	value, ok := record[field]
	if !ok {
		return 0, fmt.Errorf("%w: %s", ErrAvroFieldMissing, field)
	}

	int64Value, ok := value.(int64)
	if !ok {
		return 0, fmt.Errorf("%w: %s", ErrAvroFieldTypeInvalid, field)
	}

	return int64Value, nil
}

func requiredString(record map[string]any, field string) (string, error) {
	value, ok := record[field]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrAvroFieldMissing, field)
	}

	stringValue, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrAvroFieldTypeInvalid, field)
	}

	return stringValue, nil
}

func requiredInt64Slice(record map[string]any, field string) ([]int64, error) {
	value, ok := record[field]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrAvroFieldMissing, field)
	}

	items, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrAvroFieldListTypeInvalid, field)
	}

	result := make([]int64, 0, len(items))
	for _, item := range items {
		int64Item, isInt64 := item.(int64)
		if !isInt64 {
			return nil, fmt.Errorf("%w: %s", ErrAvroFieldTypeInvalid, field)
		}

		result = append(result, int64Item)
	}

	return result, nil
}
