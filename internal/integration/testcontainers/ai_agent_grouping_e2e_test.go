//go:build integration
// +build integration

package testcontainers_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	segmentio "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tckafka "github.com/testcontainers/testcontainers-go/modules/kafka"

	appcommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/grouping"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/filter"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/prioritizer"
	aiagentconfig "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	kafkain "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/in/kafka"
	kafkaout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/out/kafka"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
)

// TC-3.1
func TestAIAgentGroupingE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	kafkaContainer, err := tckafka.Run(ctx, kafkaE2EImage, tckafka.WithClusterID("ai-agent-grouping-e2e-1"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, testcontainers.TerminateContainer(kafkaContainer)) })

	brokers, err := kafkaContainer.Brokers(ctx)
	require.NoError(t, err)

	ts := time.Now().UnixNano()
	rawTopic := fmt.Sprintf("link.raw-updates.grouping-e2e.%d", ts)
	processedTopic := fmt.Sprintf("link.processed-updates.grouping-e2e.%d", ts)
	dlqTopic := fmt.Sprintf("link.raw-updates.dlq.grouping-e2e.%d", ts)

	for _, topic := range []string{rawTopic, processedTopic, dlqTopic} {
		createKafkaTopic(t, ctx, brokers[0], topic)
	}

	registry := newAIAgentSchemaRegistry(rawTopic, processedTopic)
	t.Cleanup(registry.Close)

	publisher, err := kafkaout.NewPublisher(&aiagentconfig.KafkaOutConfig{
		Brokers:           brokers,
		Topic:             processedTopic,
		ClientID:          "ai-agent-grouping-e2e-producer",
		DialTimeoutSec:    5,
		WriteTimeoutSec:   5,
		BatchTimeoutMs:    10,
		RequiredAcks:      "one",
		SchemaRegistryURL: registry.URL,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, publisher.Close()) })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	aggregator := grouping.New(grouping.Config{Window: 500 * time.Millisecond, MaxSize: 100}, publisher, logger)
	t.Cleanup(func() { require.NoError(t, aggregator.Close()) })

	classifier := prioritizer.New(prioritizer.Rules{
		HighKeywords: []string{"critical"},
		LowKeywords:  []string{"chore"},
	})

	handler := appcommand.NewProcessRawUpdateHandler(
		filter.NewPipeline(filter.Rules{}),
		noopAISummarizer{},
		classifier,
		aggregator,
		500,
		logger,
	)

	consumer, err := kafkain.NewConsumer(
		&aiagentconfig.KafkaInConfig{
			Brokers:           brokers,
			Topic:             rawTopic,
			GroupID:           "ai-agent-grouping-e2e-consumer",
			ClientID:          "ai-agent-grouping-e2e-consumer",
			DialTimeoutSec:    5,
			MaxWaitMs:         100,
			CommitIntervalMs:  100,
			RetryAttempts:     3,
			InitialBackoffMs:  100,
			MaxBackoffMs:      1000,
			DLQTopic:          dlqTopic,
			SchemaRegistryURL: registry.URL,
		},
		logger,
		handler,
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, consumer.Close()) })

	consumerCtx, stopConsumer := context.WithCancel(ctx)
	defer stopConsumer()
	consumerDone := make(chan error, 1)
	go func() { consumerDone <- consumer.Run(consumerCtx) }()

	registryClient, err := contractsavro.NewSchemaRegistryClient(registry.URL, 5*time.Second)
	require.NoError(t, err)
	rawSerde, err := contractsavro.NewRawUpdateSerDe(registryClient)
	require.NoError(t, err)

	writer := &segmentio.Writer{
		Addr:         segmentio.TCP(brokers...),
		Topic:        rawTopic,
		RequiredAcks: segmentio.RequireOne,
		Async:        false,
	}
	t.Cleanup(func() { _ = writer.Close() })

	const targetChat int64 = 999
	events := []contracts.RawLinkUpdateEvent{
		{LinkID: 11, LinkURL: "https://example.com/a", Description: "minor doc update", Author: "alice", TgChatIDs: []int64{targetChat}},
		{LinkID: 12, LinkURL: "https://example.com/b", Description: "critical security fix", Author: "alice", TgChatIDs: []int64{targetChat}},
		{LinkID: 13, LinkURL: "https://example.com/c", Description: "regular release notes", Author: "alice", TgChatIDs: []int64{targetChat}},
	}
	for _, evt := range events {
		payload, encErr := rawSerde.Encode(ctx, rawTopic, evt)
		require.NoError(t, encErr)
		require.NoError(t, writer.WriteMessages(ctx, segmentio.Message{Value: payload}))
	}

	processedRegistryClient, err := contractsavro.NewSchemaRegistryClient(registry.URL, 5*time.Second)
	require.NoError(t, err)
	processedSerde, err := contractsavro.NewProcessedUpdateSerDe(processedRegistryClient)
	require.NoError(t, err)

	reader := segmentio.NewReader(segmentio.ReaderConfig{
		Brokers: brokers,
		Topic:   processedTopic,
		GroupID: "ai-agent-grouping-e2e-verify",
		MaxWait: 500 * time.Millisecond,
	})
	t.Cleanup(func() { _ = reader.Close() })

	readCtx, readCancel := context.WithTimeout(ctx, 15*time.Second)
	defer readCancel()

	msg, err := reader.ReadMessage(readCtx)
	require.NoError(t, err)

	got, err := processedSerde.Decode(ctx, msg.Value)
	require.NoError(t, err)

	assert.Equal(t, []int64{targetChat}, got.TgChatIDs)
	assert.Equal(t, "HIGH", got.Priority)
	blocks := strings.Split(strings.TrimSpace(got.Description), "\n\n")
	assert.Equal(t, 3, len(blocks), "expected 3 item blocks")
	for i, block := range blocks {
		assert.True(t, strings.HasPrefix(block, fmt.Sprintf("%d. ", i+1)),
			"block %d should start with number, got %q", i+1, block)
	}
	assert.Contains(t, got.Description, "critical security fix")

	extraCtx, extraCancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer extraCancel()
	if _, extraErr := reader.ReadMessage(extraCtx); extraErr == nil {
		t.Fatal("unexpected extra processed message — grouping did not collapse updates")
	}

	stopConsumer()
	select {
	case err := <-consumerDone:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for consumer shutdown")
	}
}

// TC-3.2
func TestAIAgentGroupingFilteredE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	kafkaContainer, err := tckafka.Run(ctx, kafkaE2EImage, tckafka.WithClusterID("ai-agent-grouping-e2e-2"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, testcontainers.TerminateContainer(kafkaContainer)) })

	brokers, err := kafkaContainer.Brokers(ctx)
	require.NoError(t, err)

	ts := time.Now().UnixNano()
	rawTopic := fmt.Sprintf("link.raw-updates.grouping-filter-e2e.%d", ts)
	processedTopic := fmt.Sprintf("link.processed-updates.grouping-filter-e2e.%d", ts)
	dlqTopic := fmt.Sprintf("link.raw-updates.dlq.grouping-filter-e2e.%d", ts)

	for _, topic := range []string{rawTopic, processedTopic, dlqTopic} {
		createKafkaTopic(t, ctx, brokers[0], topic)
	}

	registry := newAIAgentSchemaRegistry(rawTopic, processedTopic)
	t.Cleanup(registry.Close)

	publisher, err := kafkaout.NewPublisher(&aiagentconfig.KafkaOutConfig{
		Brokers:           brokers,
		Topic:             processedTopic,
		ClientID:          "ai-agent-grouping-filter-e2e-producer",
		DialTimeoutSec:    5,
		WriteTimeoutSec:   5,
		BatchTimeoutMs:    10,
		RequiredAcks:      "one",
		SchemaRegistryURL: registry.URL,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, publisher.Close()) })

	const window = 500 * time.Millisecond
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	aggregator := grouping.New(grouping.Config{Window: window, MaxSize: 100}, publisher, logger)
	t.Cleanup(func() { require.NoError(t, aggregator.Close()) })

	handler := appcommand.NewProcessRawUpdateHandler(
		filter.NewPipeline(filter.Rules{StopWords: []string{"spam"}}),
		noopAISummarizer{},
		prioritizer.New(prioritizer.Rules{}),
		aggregator,
		500,
		logger,
	)

	consumer, err := kafkain.NewConsumer(
		&aiagentconfig.KafkaInConfig{
			Brokers:           brokers,
			Topic:             rawTopic,
			GroupID:           "ai-agent-grouping-filter-e2e-consumer",
			ClientID:          "ai-agent-grouping-filter-e2e-consumer",
			DialTimeoutSec:    5,
			MaxWaitMs:         100,
			CommitIntervalMs:  100,
			RetryAttempts:     3,
			InitialBackoffMs:  100,
			MaxBackoffMs:      1000,
			DLQTopic:          dlqTopic,
			SchemaRegistryURL: registry.URL,
		},
		logger,
		handler,
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, consumer.Close()) })

	consumerCtx, stopConsumer := context.WithCancel(ctx)
	defer stopConsumer()
	consumerDone := make(chan error, 1)
	go func() { consumerDone <- consumer.Run(consumerCtx) }()

	registryClient, err := contractsavro.NewSchemaRegistryClient(registry.URL, 5*time.Second)
	require.NoError(t, err)
	rawSerde, err := contractsavro.NewRawUpdateSerDe(registryClient)
	require.NoError(t, err)

	writer := &segmentio.Writer{
		Addr:         segmentio.TCP(brokers...),
		Topic:        rawTopic,
		RequiredAcks: segmentio.RequireOne,
		Async:        false,
	}
	t.Cleanup(func() { _ = writer.Close() })

	payload, err := rawSerde.Encode(ctx, rawTopic, contracts.RawLinkUpdateEvent{
		LinkID:      77,
		LinkURL:     "https://example.com/spam",
		Description: "please buy spam now",
		Author:      "alice",
		TgChatIDs:   []int64{555},
	})
	require.NoError(t, err)
	require.NoError(t, writer.WriteMessages(ctx, segmentio.Message{Value: payload}))

	reader := segmentio.NewReader(segmentio.ReaderConfig{
		Brokers: brokers,
		Topic:   processedTopic,
		GroupID: "ai-agent-grouping-filter-e2e-verify",
		MaxWait: 200 * time.Millisecond,
	})
	t.Cleanup(func() { _ = reader.Close() })

	readCtx, readCancel := context.WithTimeout(ctx, 2*window+1500*time.Millisecond)
	defer readCancel()
	_, readErr := reader.ReadMessage(readCtx)
	require.ErrorIs(t, readErr, context.DeadlineExceeded,
		"expected no processed message for filtered update, got: %v", readErr)

	stopConsumer()
	select {
	case err := <-consumerDone:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for consumer shutdown")
	}
}
