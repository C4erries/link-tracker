package outbox

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

var (
	ErrOutboxEventNil             = errors.New("outbox event is nil")
	ErrOutboxEventIDRequired      = errors.New("outbox event id is required")
	ErrOutboxEventTypeRequired    = errors.New("outbox event type is required")
	ErrOutboxEventPayloadRequired = errors.New("outbox event payload is required")
	ErrOutboxEventPayloadInvalid  = errors.New("outbox event payload is invalid")
	ErrOutboxEventHeadersInvalid  = errors.New("outbox event headers is invalid")
	ErrOutboxEventStatusInvalid   = errors.New("outbox event status is invalid")
)

type outboxStatus string

const (
	outboxStatusPending outboxStatus = "pending"
	outboxStatusSent    outboxStatus = "sent"
	outboxStatusFailed  outboxStatus = "failed"
)

type outboxEvent struct {
	ID           uuid.UUID
	EventType    contracts.EventType
	Payload      []byte
	Headers      []byte
	CreatedAt    time.Time
	Attempts     int
	Status       outboxStatus
	DedupKey     *string
	PartitionKey *string
}

func newPendingOutboxEvent(ev *contracts.OutboxEvent) *outboxEvent {
	if ev == nil {
		return nil
	}

	return &outboxEvent{
		ID:           ev.ID,
		EventType:    ev.EventType,
		Payload:      ev.Payload,
		Headers:      ev.Headers,
		Attempts:     ev.Attempts,
		Status:       outboxStatusPending,
		DedupKey:     ev.DedupKey,
		PartitionKey: ev.PartitionKey,
	}
}

func (ev *outboxEvent) validate() error {
	if ev == nil {
		return ErrOutboxEventNil
	}

	if ev.ID == uuid.Nil {
		return ErrOutboxEventIDRequired
	}

	if strings.TrimSpace(ev.EventType.String()) == "" {
		return ErrOutboxEventTypeRequired
	}

	if len(ev.Payload) == 0 {
		return ErrOutboxEventPayloadRequired
	}

	if !json.Valid(ev.Payload) {
		return ErrOutboxEventPayloadInvalid
	}

	if len(ev.Headers) > 0 && !json.Valid(ev.Headers) {
		return ErrOutboxEventHeadersInvalid
	}

	if !isValidOutboxStatus(ev.Status) {
		return ErrOutboxEventStatusInvalid
	}

	return nil
}

func isValidOutboxStatus(status outboxStatus) bool {
	switch status {
	case outboxStatusPending, outboxStatusSent, outboxStatusFailed:
		return true
	default:
		return false
	}
}
