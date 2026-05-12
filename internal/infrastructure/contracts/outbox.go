package contracts

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

type EventType string

const LinkUpdateEventType EventType = "link-update"

var (
	ErrTopicResolverMapNil       = errors.New("topic resolver map is nil")
	ErrTopicResolverMappingEmpty = errors.New("topic resolver mapping is empty")
	ErrTopicResolverEventEmpty   = errors.New("topic resolver event type is empty")
	ErrTopicResolverEventMissing = errors.New("topic resolver event type is missing")
	ErrTopicResolverEventInvalid = errors.New("topic resolver event type is invalid")
	ErrTopicResolverTopicEmpty   = errors.New("topic resolver topic is empty")
	ErrTopicResolverTopicInvalid = errors.New("topic resolver topic is invalid")
	ErrTopicNotFound             = errors.New("topic for event type is not configured")
)

var (
	eventTypePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	topicPattern     = regexp.MustCompile(`^[a-z0-9]+(?:\.[a-z0-9]+)+$`)
)

var knownEventTypes = []EventType{
	LinkUpdateEventType,
}

type OutboxEvent struct {
	ID           uuid.UUID
	EventType    EventType
	Payload      []byte
	Headers      []byte
	Attempts     int
	DedupKey     *string
	PartitionKey *string
}

func (t EventType) String() string {
	return string(t)
}

func KnownEventTypes() []EventType {
	return append([]EventType(nil), knownEventTypes...)
}

type TopicResolver struct {
	topicByEventType map[EventType]string
}

func NewTopicResolver(topicByEventType map[string]string) (*TopicResolver, error) {
	if len(topicByEventType) == 0 {
		return nil, ErrTopicResolverMappingEmpty
	}

	validated := make(map[EventType]string, len(topicByEventType))
	for rawEventType, topic := range topicByEventType {
		eventType := EventType(rawEventType)

		if err := validateEventType(eventType); err != nil {
			return nil, err
		}

		if err := validateTopic(eventType, topic); err != nil {
			return nil, err
		}

		validated[eventType] = topic
	}

	for _, eventType := range KnownEventTypes() {
		if _, ok := validated[eventType]; !ok {
			return nil, fmt.Errorf("%w: event_type=%s", ErrTopicResolverEventMissing, eventType)
		}
	}

	return &TopicResolver{topicByEventType: validated}, nil
}

func (r *TopicResolver) Resolve(eventType EventType) (string, error) {
	if r.topicByEventType == nil {
		return "", ErrTopicResolverMapNil
	}

	if err := validateEventType(eventType); err != nil {
		return "", err
	}

	topic, ok := r.topicByEventType[eventType]
	if !ok {
		return "", fmt.Errorf("%w: event_type=%s", ErrTopicNotFound, eventType)
	}

	return topic, nil
}

func validateEventType(eventType EventType) error {
	if eventType == "" {
		return ErrTopicResolverEventEmpty
	}

	value := eventType.String()
	if strings.TrimSpace(value) != value {
		return fmt.Errorf("%w: event_type=%q", ErrTopicResolverEventInvalid, value)
	}

	if !eventTypePattern.MatchString(value) {
		return fmt.Errorf("%w: event_type=%q", ErrTopicResolverEventInvalid, value)
	}

	return nil
}

func validateTopic(eventType EventType, topic string) error {
	if topic == "" {
		return fmt.Errorf("%w: event_type=%s", ErrTopicResolverTopicEmpty, eventType)
	}

	if strings.TrimSpace(topic) != topic {
		return fmt.Errorf("%w: event_type=%s topic=%q", ErrTopicResolverTopicInvalid, eventType, topic)
	}

	if !topicPattern.MatchString(topic) {
		return fmt.Errorf("%w: event_type=%s topic=%q", ErrTopicResolverTopicInvalid, eventType, topic)
	}

	return nil
}
