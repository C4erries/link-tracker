package avro_test

import (
	"context"
	"encoding/json"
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

func TestLinkUpdateSerDeRoundTrip(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		topic string
		event contracts.LinkUpdateEvent
	}{
		{
			name:  "encode then decode returns same event",
			topic: "link.updates",
			event: contracts.LinkUpdateEvent{
				LinkID:    42,
				LinkURL:   "https://example.com/articles/42",
				Message:   "link changed",
				TgChatIDs: []int64{1001, 1002},
			},
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			const schemaID = 101

			var (
				registerCalls atomic.Int32
				codecCalls    atomic.Int32
			)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/subjects/"+tt.topic+"-value/versions":
					registerCalls.Add(1)

					var req struct {
						Schema     string `json:"schema"`
						SchemaType string `json:"schemaType"`
					}

					_ = json.NewDecoder(r.Body).Decode(&req)

					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(struct {
						ID uint32 `json:"id"`
					}{ID: schemaID})
				case r.Method == http.MethodGet && r.URL.Path == "/schemas/ids/101":
					codecCalls.Add(1)

					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(struct {
						Schema string `json:"schema"`
					}{Schema: avroschema.LinkUpdateEventSchema})
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			registryClient, err := avro.NewSchemaRegistryClient(server.URL, time.Second)
			require.NoError(t, err)

			serde, err := avro.NewLinkUpdateSerDe(registryClient)
			require.NoError(t, err)

			payload, err := serde.Encode(context.Background(), tt.topic, tt.event)
			require.NoError(t, err)
			require.NotEmpty(t, payload)

			gotEvent, err := serde.Decode(context.Background(), payload)
			require.NoError(t, err)
			assert.Equal(t, tt.event, gotEvent)

			assert.Equal(t, int32(1), registerCalls.Load())
			assert.Equal(t, int32(1), codecCalls.Load())
		})
	}
}

func TestLinkUpdateSerDeDecodeConfluentFormatErrors(t *testing.T) {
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

			registryClient, err := avro.NewSchemaRegistryClient("http://localhost:18085", time.Second)
			require.NoError(t, err)

			serde, err := avro.NewLinkUpdateSerDe(registryClient)
			require.NoError(t, err)

			_, err = serde.Decode(context.Background(), tt.payload)
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
