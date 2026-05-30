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

func newRawUpdateRegistry(t *testing.T, topic string, schemaID uint32) *avro.SchemaRegistryClient {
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
			}{Schema: avroschema.RawLinkUpdateEventSchema})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client, err := avro.NewSchemaRegistryClient(server.URL, time.Second)
	require.NoError(t, err)

	return client
}

func TestRawUpdateSerDeRoundTrip(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		topic string
		event contracts.RawLinkUpdateEvent
	}{
		{
			name:  "full event with author",
			topic: "link.raw-updates",
			event: contracts.RawLinkUpdateEvent{
				LinkID:      42,
				LinkURL:     "https://github.com/org/repo/pull/1",
				Description: "PR merged: fix critical bug",
				Author:      "octocat",
				TgChatIDs:   []int64{1001, 1002},
			},
		},
		{
			name:  "empty author is allowed",
			topic: "link.raw-updates",
			event: contracts.RawLinkUpdateEvent{
				LinkID:      7,
				LinkURL:     "https://example.com",
				Description: "some update",
				Author:      "",
				TgChatIDs:   []int64{2001},
			},
		},
		{
			name:  "with title round-trips correctly",
			topic: "link.raw-updates",
			event: contracts.RawLinkUpdateEvent{
				LinkID:      8,
				LinkURL:     "https://github.com/org/repo/issues/42",
				Description: "issue body",
				Title:       "Add feature X",
				Author:      "octocat",
				TgChatIDs:   []int64{3001},
			},
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			const schemaID = uint32(202)

			registry := newRawUpdateRegistry(t, tt.topic, schemaID)

			serde, err := avro.NewRawUpdateSerDe(registry)
			require.NoError(t, err)

			payload, err := serde.Encode(context.Background(), tt.topic, tt.event)
			require.NoError(t, err)
			require.NotEmpty(t, payload)

			got, err := serde.Decode(context.Background(), payload)
			require.NoError(t, err)
			assert.Equal(t, tt.event, got)
		})
	}
}

func TestRawUpdateSerDeEncodeErrors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		topic   string
		event   contracts.RawLinkUpdateEvent
		wantErr error
	}{
		{
			name:    "empty topic",
			topic:   "",
			event:   contracts.RawLinkUpdateEvent{TgChatIDs: []int64{1}},
			wantErr: avro.ErrTopicRequired,
		},
		{
			name:    "empty tgChatIds",
			topic:   "link.raw-updates",
			event:   contracts.RawLinkUpdateEvent{TgChatIDs: nil},
			wantErr: avro.ErrAvroChatIDsRequired,
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry, err := avro.NewSchemaRegistryClient("http://localhost:18085", time.Second)
			require.NoError(t, err)

			serde, err := avro.NewRawUpdateSerDe(registry)
			require.NoError(t, err)

			_, err = serde.Encode(context.Background(), tt.topic, tt.event)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestRawUpdateSerDeDecodeConfluentFormatErrors(t *testing.T) {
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

			serde, err := avro.NewRawUpdateSerDe(registry)
			require.NoError(t, err)

			_, err = serde.Decode(context.Background(), tt.payload)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestRawUpdateSerDeRegisterAndCodecCalls(t *testing.T) {
	t.Parallel()

	const (
		topic    = "link.raw-updates"
		schemaID = uint32(202)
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
			}{Schema: avroschema.RawLinkUpdateEventSchema})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	registry, err := avro.NewSchemaRegistryClient(server.URL, time.Second)
	require.NoError(t, err)

	serde, err := avro.NewRawUpdateSerDe(registry)
	require.NoError(t, err)

	event := contracts.RawLinkUpdateEvent{
		LinkID: 1, LinkURL: "https://x.com", Description: "d", TgChatIDs: []int64{1},
	}

	payload, err := serde.Encode(context.Background(), topic, event)
	require.NoError(t, err)

	_, err = serde.Decode(context.Background(), payload)
	require.NoError(t, err)

	assert.Equal(t, int32(1), registerCalls.Load(), "schema registered once")
	assert.Equal(t, int32(1), codecCalls.Load(), "codec fetched once")
}
