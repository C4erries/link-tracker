package avro_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	avroschema "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/api/avro"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
)

func newProcessedUpdateRegistry(t *testing.T, topic string, schemaID uint32) *avro.SchemaRegistryClient {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/config/"+topic+"-value":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				Compatibility string `json:"compatibility"`
			}{Compatibility: "FORWARD"})
		case r.Method == http.MethodPost && r.URL.Path == "/subjects/"+topic+"-value/versions":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				ID uint32 `json:"id"`
			}{ID: schemaID})
		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/schemas/ids/%d", schemaID):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				Schema string `json:"schema"`
			}{Schema: avroschema.ProcessedLinkUpdateEventSchema})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client, err := avro.NewSchemaRegistryClient(server.URL, time.Second)
	require.NoError(t, err)

	return client
}

func TestProcessedUpdateSerDeRoundTrip(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		event contracts.ProcessedLinkUpdateEvent
	}{
		{
			name: "priority MEDIUM",
			event: contracts.ProcessedLinkUpdateEvent{
				LinkID:      42,
				Description: "fix: resolved issue",
				TgChatIDs:   []int64{1001, 1002},
				Priority:    "MEDIUM",
			},
		},
		{
			name: "priority LOW",
			event: contracts.ProcessedLinkUpdateEvent{
				LinkID:      7,
				Description: "chore: minor update",
				TgChatIDs:   []int64{2001},
				Priority:    "LOW",
			},
		},
		{
			name: "priority HIGH",
			event: contracts.ProcessedLinkUpdateEvent{
				LinkID:      99,
				Description: "critical: security patch",
				TgChatIDs:   []int64{3001, 3002, 3003},
				Priority:    "HIGH",
			},
		},
		{
			name: "empty priority defaults to MEDIUM",
			event: contracts.ProcessedLinkUpdateEvent{
				LinkID:      1,
				Description: "some update",
				TgChatIDs:   []int64{1},
				Priority:    "",
			},
		},
		{
			name: "with title round-trips correctly",
			event: contracts.ProcessedLinkUpdateEvent{
				LinkID:      5,
				Description: "body text",
				Title:       "Fix: memory leak in handler",
				TgChatIDs:   []int64{1},
				Priority:    "HIGH",
			},
		},
		{
			name: "count round-trips correctly",
			event: contracts.ProcessedLinkUpdateEvent{
				LinkID:      6,
				Description: "1. fix A\n\n2. fix B",
				TgChatIDs:   []int64{1},
				Priority:    "MEDIUM",
				Count:       2,
			},
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			const (
				topic    = "link.processed-updates"
				schemaID = uint32(303)
			)

			registry := newProcessedUpdateRegistry(t, topic, schemaID)

			serde, err := avro.NewProcessedUpdateSerDe(registry)
			require.NoError(t, err)

			payload, err := serde.Encode(context.Background(), topic, tt.event)
			require.NoError(t, err)
			require.NotEmpty(t, payload)

			got, err := serde.Decode(context.Background(), payload)
			require.NoError(t, err)

			wantPriority := tt.event.Priority
			if wantPriority == "" {
				wantPriority = "MEDIUM"
			}

			wantCount := tt.event.Count
			if wantCount < 1 {
				wantCount = 1
			}

			assert.Equal(t, tt.event.LinkID, got.LinkID)
			assert.Equal(t, tt.event.Description, got.Description)
			assert.Equal(t, tt.event.Title, got.Title)
			assert.Equal(t, tt.event.TgChatIDs, got.TgChatIDs)
			assert.Equal(t, wantPriority, got.Priority)
			assert.Equal(t, wantCount, got.Count)
		})
	}
}

func TestProcessedUpdateSerDeEncodeErrors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		topic   string
		event   contracts.ProcessedLinkUpdateEvent
		wantErr error
	}{
		{
			name:    "empty topic",
			topic:   "",
			event:   contracts.ProcessedLinkUpdateEvent{TgChatIDs: []int64{1}, Priority: "MEDIUM"},
			wantErr: avro.ErrTopicRequired,
		},
		{
			name:    "empty tgChatIds",
			topic:   "link.processed-updates",
			event:   contracts.ProcessedLinkUpdateEvent{TgChatIDs: nil, Priority: "MEDIUM"},
			wantErr: avro.ErrAvroChatIDsRequired,
		},
		{
			name:    "invalid priority",
			topic:   "link.processed-updates",
			event:   contracts.ProcessedLinkUpdateEvent{TgChatIDs: []int64{1}, Priority: "CRITICAL"},
			wantErr: avro.ErrAvroPriorityInvalid,
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry, err := avro.NewSchemaRegistryClient("http://localhost:18085", time.Second)
			require.NoError(t, err)

			serde, err := avro.NewProcessedUpdateSerDe(registry)
			require.NoError(t, err)

			_, err = serde.Encode(context.Background(), tt.topic, tt.event)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestProcessedUpdateSerDeDecodeConfluentFormatErrors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		payload []byte
		wantErr error
	}{
		{
			name:    "too short payload",
			payload: []byte{0x00, 0x01},
			wantErr: avro.ErrWirePayloadTooShort,
		},
		{
			name:    "unsupported magic byte",
			payload: []byte{0x01, 0x00, 0x00, 0x00, 0x65},
			wantErr: avro.ErrUnsupportedWireFormat,
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry, err := avro.NewSchemaRegistryClient("http://localhost:18085", time.Second)
			require.NoError(t, err)

			serde, err := avro.NewProcessedUpdateSerDe(registry)
			require.NoError(t, err)

			_, err = serde.Decode(context.Background(), tt.payload)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestProcessedUpdateSerDeRegisterAndCodecCalls(t *testing.T) {
	t.Parallel()

	const (
		topic    = "link.processed-updates"
		schemaID = uint32(303)
	)

	var (
		registerCalls atomic.Int32
		codecCalls    atomic.Int32
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/config/"+topic+"-value":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				Compatibility string `json:"compatibility"`
			}{Compatibility: "FORWARD"})
		case r.Method == http.MethodPost && r.URL.Path == "/subjects/"+topic+"-value/versions":
			registerCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				ID uint32 `json:"id"`
			}{ID: schemaID})
		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/schemas/ids/%d", schemaID):
			codecCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				Schema string `json:"schema"`
			}{Schema: avroschema.ProcessedLinkUpdateEventSchema})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	registry, err := avro.NewSchemaRegistryClient(server.URL, time.Second)
	require.NoError(t, err)

	serde, err := avro.NewProcessedUpdateSerDe(registry)
	require.NoError(t, err)

	event := contracts.ProcessedLinkUpdateEvent{
		LinkID: 1, Description: "d", TgChatIDs: []int64{1}, Priority: "MEDIUM",
	}

	payload, err := serde.Encode(context.Background(), topic, event)
	require.NoError(t, err)

	_, err = serde.Decode(context.Background(), payload)
	require.NoError(t, err)

	assert.Equal(t, int32(1), registerCalls.Load(), "schema registered once")
	assert.Equal(t, int32(1), codecCalls.Load(), "codec fetched once")
}
