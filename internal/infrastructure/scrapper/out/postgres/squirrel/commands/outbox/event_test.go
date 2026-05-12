//nolint:testpackage // Tests cover unexported storage DTO validation.
package outbox

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

func TestOutboxEventValidate(t *testing.T) {
	t.Parallel()

	validEvent := func() *outboxEvent {
		return &outboxEvent{
			ID:        uuid.New(),
			EventType: contracts.LinkUpdateEventType,
			Payload:   []byte(`{"linkId":1}`),
			Status:    outboxStatusPending,
		}
	}

	tests := []struct {
		name    string
		event   *outboxEvent
		wantErr error
	}{
		{
			name:  "valid event",
			event: validEvent(),
		},
		{
			name: "invalid payload",
			event: func() *outboxEvent {
				event := validEvent()
				event.Payload = []byte(`{`)

				return event
			}(),
			wantErr: ErrOutboxEventPayloadInvalid,
		},
		{
			name: "invalid status",
			event: func() *outboxEvent {
				event := validEvent()
				event.Status = outboxStatus("unknown")

				return event
			}(),
			wantErr: ErrOutboxEventStatusInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.event.validate()
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}

			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestNewPendingOutboxEvent(t *testing.T) {
	t.Parallel()

	dedupKey := "dedup-42"
	partitionKey := "42"
	source := contracts.OutboxEvent{
		ID:           uuid.New(),
		EventType:    contracts.LinkUpdateEventType,
		Payload:      []byte(`{"linkId":42}`),
		Attempts:     2,
		DedupKey:     &dedupKey,
		PartitionKey: &partitionKey,
	}

	event := newPendingOutboxEvent(&source)

	require.NotNil(t, event)
	assert.Equal(t, source.ID, event.ID)
	assert.Equal(t, source.EventType, event.EventType)
	assert.Equal(t, source.Payload, event.Payload)
	assert.Equal(t, source.Attempts, event.Attempts)
	assert.Equal(t, source.DedupKey, event.DedupKey)
	assert.Equal(t, source.PartitionKey, event.PartitionKey)
	assert.Equal(t, outboxStatusPending, event.Status)
}
