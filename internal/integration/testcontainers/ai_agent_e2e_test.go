//go:build integration
// +build integration

package testcontainers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	segmentio "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tckafka "github.com/testcontainers/testcontainers-go/modules/kafka"

	avroschema "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/api/avro"
	appcommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/filter"
	aiagentconfig "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	kafkain "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/in/kafka"
	kafkaout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/out/kafka"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
)

// TC-1.1: valid RawLinkUpdate → ai-agent consumer processes → message in link.processed-updates.
func TestAIAgentPipelineE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	kafkaContainer, err := tckafka.Run(ctx, kafkaE2EImage, tckafka.WithClusterID("ai-agent-e2e-1"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, testcontainers.TerminateContainer(kafkaContainer)) })

	brokers, err := kafkaContainer.Brokers(ctx)
	require.NoError(t, err)

	ts := time.Now().UnixNano()
	rawTopic := fmt.Sprintf("link.raw-updates.e2e.%d", ts)
	processedTopic := fmt.Sprintf("link.processed-updates.e2e.%d", ts)
	dlqTopic := fmt.Sprintf("link.raw-updates.dlq.e2e.%d", ts)

	for _, topic := range []string{rawTopic, processedTopic, dlqTopic} {
		createKafkaTopic(t, ctx, brokers[0], topic)
	}

	registry := newAIAgentSchemaRegistry(rawTopic, processedTopic)
	t.Cleanup(registry.Close)

	publisher, err := kafkaout.NewPublisher(&aiagentconfig.KafkaOutConfig{
		Brokers:           brokers,
		Topic:             processedTopic,
		ClientID:          "ai-agent-e2e-producer",
		DialTimeoutSec:    5,
		WriteTimeoutSec:   5,
		BatchTimeoutMs:    10,
		RequiredAcks:      "one",
		SchemaRegistryURL: registry.URL,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, publisher.Close()) })

	handler := appcommand.NewProcessRawUpdateHandler(
		filter.NewPipeline(filter.Rules{}),
		noopAISummarizer{},
		publisher,
		500,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	consumer, err := kafkain.NewConsumer(
		&aiagentconfig.KafkaInConfig{
			Brokers:           brokers,
			Topic:             rawTopic,
			GroupID:           "ai-agent-e2e-consumer",
			ClientID:          "ai-agent-e2e-consumer",
			DialTimeoutSec:    5,
			MaxWaitMs:         100,
			CommitIntervalMs:  100,
			RetryAttempts:     3,
			InitialBackoffMs:  100,
			MaxBackoffMs:      1000,
			DLQTopic:          dlqTopic,
			SchemaRegistryURL: registry.URL,
		},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		handler,
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, consumer.Close()) })

	consumerCtx, stopConsumer := context.WithCancel(ctx)
	defer stopConsumer()
	consumerDone := make(chan error, 1)
	go func() { consumerDone <- consumer.Run(consumerCtx) }()

	// Publish a valid raw event.
	registryClient, err := contractsavro.NewSchemaRegistryClient(registry.URL, 5*time.Second)
	require.NoError(t, err)
	rawSerde, err := contractsavro.NewRawUpdateSerDe(registryClient)
	require.NoError(t, err)

	payload, err := rawSerde.Encode(ctx, rawTopic, contracts.RawLinkUpdateEvent{
		LinkID:      42,
		LinkURL:     "https://example.com/repo",
		Description: "new release published",
		Author:      "octocat",
		TgChatIDs:   []int64{1001, 1002},
	})
	require.NoError(t, err)

	writer := &segmentio.Writer{
		Addr:         segmentio.TCP(brokers...),
		Topic:        rawTopic,
		RequiredAcks: segmentio.RequireOne,
		Async:        false,
	}
	t.Cleanup(func() { _ = writer.Close() })

	err = writer.WriteMessages(ctx, segmentio.Message{Value: payload})
	require.NoError(t, err)

	// Read from processed-updates and verify.
	reader := segmentio.NewReader(segmentio.ReaderConfig{
		Brokers: brokers,
		Topic:   processedTopic,
		GroupID: "ai-agent-e2e-verify",
		MaxWait: 500 * time.Millisecond,
	})
	t.Cleanup(func() { _ = reader.Close() })

	processedRegistryClient, err := contractsavro.NewSchemaRegistryClient(registry.URL, 5*time.Second)
	require.NoError(t, err)
	processedSerde, err := contractsavro.NewProcessedUpdateSerDe(processedRegistryClient)
	require.NoError(t, err)

	msg, err := reader.ReadMessage(ctx)
	require.NoError(t, err)

	got, err := processedSerde.Decode(ctx, msg.Value)
	require.NoError(t, err)

	assert.Equal(t, int64(42), got.LinkID)
	assert.Equal(t, "new release published", got.Description)
	assert.Equal(t, []int64{1001, 1002}, got.TgChatIDs)
	assert.Equal(t, "NORMAL", got.Priority)

	stopConsumer()
	select {
	case err := <-consumerDone:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for consumer shutdown")
	}
}

// TC-1.2: bad payload → DLQ; subsequent valid message → link.processed-updates.
func TestAIAgentDLQE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	kafkaContainer, err := tckafka.Run(ctx, kafkaE2EImage, tckafka.WithClusterID("ai-agent-e2e-2"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, testcontainers.TerminateContainer(kafkaContainer)) })

	brokers, err := kafkaContainer.Brokers(ctx)
	require.NoError(t, err)

	ts := time.Now().UnixNano()
	rawTopic := fmt.Sprintf("link.raw-updates.dlq-e2e.%d", ts)
	processedTopic := fmt.Sprintf("link.processed-updates.dlq-e2e.%d", ts)
	dlqTopic := fmt.Sprintf("link.raw-updates.dlq.dlq-e2e.%d", ts)

	for _, topic := range []string{rawTopic, processedTopic, dlqTopic} {
		createKafkaTopic(t, ctx, brokers[0], topic)
	}

	registry := newAIAgentSchemaRegistry(rawTopic, processedTopic)
	t.Cleanup(registry.Close)

	publisher, err := kafkaout.NewPublisher(&aiagentconfig.KafkaOutConfig{
		Brokers:           brokers,
		Topic:             processedTopic,
		ClientID:          "ai-agent-dlq-e2e-producer",
		DialTimeoutSec:    5,
		WriteTimeoutSec:   5,
		BatchTimeoutMs:    10,
		RequiredAcks:      "one",
		SchemaRegistryURL: registry.URL,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, publisher.Close()) })

	handler := appcommand.NewProcessRawUpdateHandler(
		filter.NewPipeline(filter.Rules{}),
		noopAISummarizer{},
		publisher,
		500,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	consumer, err := kafkain.NewConsumer(
		&aiagentconfig.KafkaInConfig{
			Brokers:           brokers,
			Topic:             rawTopic,
			GroupID:           "ai-agent-dlq-e2e-consumer",
			ClientID:          "ai-agent-dlq-e2e-consumer",
			DialTimeoutSec:    5,
			MaxWaitMs:         100,
			CommitIntervalMs:  100,
			RetryAttempts:     1,
			InitialBackoffMs:  50,
			MaxBackoffMs:      100,
			DLQTopic:          dlqTopic,
			SchemaRegistryURL: registry.URL,
		},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		handler,
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, consumer.Close()) })

	consumerCtx, stopConsumer := context.WithCancel(ctx)
	defer stopConsumer()
	consumerDone := make(chan error, 1)
	go func() { consumerDone <- consumer.Run(consumerCtx) }()

	rawWriter := &segmentio.Writer{
		Addr:         segmentio.TCP(brokers...),
		Topic:        rawTopic,
		RequiredAcks: segmentio.RequireOne,
		Async:        false,
	}
	t.Cleanup(func() { _ = rawWriter.Close() })

	// Publish corrupt payload → should go to DLQ.
	err = rawWriter.WriteMessages(ctx, segmentio.Message{Value: []byte("not-avro-garbage")})
	require.NoError(t, err)

	dlqReader := segmentio.NewReader(segmentio.ReaderConfig{
		Brokers: brokers,
		Topic:   dlqTopic,
		GroupID: "ai-agent-dlq-e2e-dlq-verify",
		MaxWait: 500 * time.Millisecond,
	})
	t.Cleanup(func() { _ = dlqReader.Close() })

	dlqMsg, err := dlqReader.ReadMessage(ctx)
	require.NoError(t, err)
	assert.Equal(t, []byte("not-avro-garbage"), dlqMsg.Value)

	// Publish valid raw event; it must be processed normally.
	registryClient, err := contractsavro.NewSchemaRegistryClient(registry.URL, 5*time.Second)
	require.NoError(t, err)
	rawSerde, err := contractsavro.NewRawUpdateSerDe(registryClient)
	require.NoError(t, err)

	payload, err := rawSerde.Encode(ctx, rawTopic, contracts.RawLinkUpdateEvent{
		LinkID:      99,
		LinkURL:     "https://example.com/issue",
		Description: "issue closed",
		Author:      "user",
		TgChatIDs:   []int64{2001},
	})
	require.NoError(t, err)

	err = rawWriter.WriteMessages(ctx, segmentio.Message{Value: payload})
	require.NoError(t, err)

	processedReader := segmentio.NewReader(segmentio.ReaderConfig{
		Brokers: brokers,
		Topic:   processedTopic,
		GroupID: "ai-agent-dlq-e2e-processed-verify",
		MaxWait: 500 * time.Millisecond,
	})
	t.Cleanup(func() { _ = processedReader.Close() })

	msg, err := processedReader.ReadMessage(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, msg.Value)

	stopConsumer()
	select {
	case err := <-consumerDone:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for consumer shutdown")
	}
}

// newAIAgentSchemaRegistry serves both raw-updates and processed-updates subjects.
func newAIAgentSchemaRegistry(rawTopic, processedTopic string) *httptest.Server {
	const (
		rawSchemaID       uint32 = 201
		processedSchemaID uint32 = 202
	)

	rawSubjectPath       := fmt.Sprintf("/subjects/%s-value/versions", rawTopic)
	processedSubjectPath := fmt.Sprintf("/subjects/%s-value/versions", processedTopic)
	rawSchemaPath        := fmt.Sprintf("/schemas/ids/%d", rawSchemaID)
	processedSchemaPath  := fmt.Sprintf("/schemas/ids/%d", processedSchemaID)

	schemas := map[string]string{
		rawSchemaPath:       avroschema.RawLinkUpdateEventSchema,
		processedSchemaPath: avroschema.ProcessedLinkUpdateEventSchema,
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/subjects":
			_, _ = w.Write([]byte("[]"))

		case r.Method == http.MethodPost && r.URL.Path == rawSubjectPath:
			_ = json.NewEncoder(w).Encode(struct {
				ID uint32 `json:"id"`
			}{ID: rawSchemaID})

		case r.Method == http.MethodPost && r.URL.Path == processedSubjectPath:
			_ = json.NewEncoder(w).Encode(struct {
				ID uint32 `json:"id"`
			}{ID: processedSchemaID})

		case r.Method == http.MethodGet:
			if schema, ok := schemas[r.URL.Path]; ok {
				_ = json.NewEncoder(w).Encode(struct {
					Schema string `json:"schema"`
				}{Schema: schema})
				return
			}
			http.NotFound(w, r)

		case r.Method == http.MethodPut:
			// SetCompatibility — always succeed.
			_ = json.NewEncoder(w).Encode(struct {
				Compatibility string `json:"compatibility"`
			}{Compatibility: "FORWARD"})

		default:
			http.NotFound(w, r)
		}
	}))
}

type noopAISummarizer struct{}

func (noopAISummarizer) Summarize(_ context.Context, text string, _ int) (string, error) {
	return text, nil
}

// Compile-time check.
var _ ports.Summarizer = noopAISummarizer{}
