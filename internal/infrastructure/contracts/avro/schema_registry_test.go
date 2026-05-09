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

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
)

func TestSchemaRegistryClientRegisterSchema(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		subject string
		schema  string
	}{
		{
			name:    "success",
			subject: "link.updates-value",
			schema:  `{"type":"record","name":"TestEvent","fields":[{"name":"id","type":"long"}]}`,
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				gotRequestBody struct {
					Schema     string `json:"schema"`
					SchemaType string `json:"schemaType"`
				}
				requestCount atomic.Int32
			)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/subjects/"+tt.subject+"/versions" {
					http.NotFound(w, r)
					return
				}

				requestCount.Add(1)

				_ = json.NewDecoder(r.Body).Decode(&gotRequestBody)

				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(struct {
					ID uint32 `json:"id"`
				}{ID: 42})
			}))
			defer server.Close()

			client, err := avro.NewSchemaRegistryClient(server.URL, time.Second)
			require.NoError(t, err)

			schemaID, err := client.RegisterSchema(context.Background(), tt.subject, tt.schema)
			require.NoError(t, err)

			assert.EqualValues(t, 42, schemaID)
			assert.Equal(t, int32(1), requestCount.Load())
			assert.Equal(t, tt.schema, gotRequestBody.Schema)
			assert.Equal(t, "AVRO", gotRequestBody.SchemaType)
		})
	}
}

func TestSchemaRegistryClientCodecByID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		schemaID uint32
		schema   string
	}{
		{
			name:     "success",
			schemaID: 7,
			schema:   `{"type":"record","name":"TestEvent","fields":[{"name":"id","type":"long"}]}`,
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var requestCount atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/schemas/ids/7" {
					http.NotFound(w, r)
					return
				}

				requestCount.Add(1)

				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(struct {
					Schema string `json:"schema"`
				}{Schema: tt.schema})
			}))
			defer server.Close()

			client, err := avro.NewSchemaRegistryClient(server.URL, time.Second)
			require.NoError(t, err)

			codec, err := client.CodecByID(context.Background(), tt.schemaID)
			require.NoError(t, err)
			require.NotNil(t, codec)

			payload, err := codec.BinaryFromNative(nil, map[string]any{"id": int64(1)})
			require.NoError(t, err)
			assert.NotEmpty(t, payload)
			assert.Equal(t, int32(1), requestCount.Load())
		})
	}
}

func TestSchemaRegistryClientCheckAvailable(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
	}{
		{
			name: "success",
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var requestCount atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/subjects" {
					http.NotFound(w, r)
					return
				}

				requestCount.Add(1)

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("[]"))
			}))
			defer server.Close()

			client, err := avro.NewSchemaRegistryClient(server.URL, time.Second)
			require.NoError(t, err)

			err = client.CheckAvailable(context.Background())
			require.NoError(t, err)
			assert.Equal(t, int32(1), requestCount.Load())
		})
	}
}
