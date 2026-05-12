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
	botcommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	scrapperports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	botconfig "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	kafkain "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/kafka"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	scrapperconfig "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	botkafka "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/kafka"
)

const kafkaE2EImage = "confluentinc/confluent-local:8.1.2"

func TestScrapperKafkaBotNotificationsE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	kafkaContainer, err := tckafka.Run(ctx, kafkaE2EImage, tckafka.WithClusterID("link-tracker-e2e"))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, testcontainers.TerminateContainer(kafkaContainer))
	})

	brokers, err := kafkaContainer.Brokers(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, brokers)

	topic := fmt.Sprintf("link.updates.e2e.%d", time.Now().UnixNano())
	createKafkaTopic(t, ctx, brokers[0], topic)
	schemaRegistry := newTestSchemaRegistryServer(topic)
	t.Cleanup(schemaRegistry.Close)

	handled := make(chan botcommand.NotifyLinkUpdateCommand, 1)
	consumer, err := kafkain.NewConsumer(
		&botconfig.NotificationsKafkaConfig{
			Brokers:           brokers,
			Topic:             topic,
			GroupID:           "bot-link-updates-e2e",
			ClientID:          "bot-link-updates-e2e-consumer",
			DialTimeoutSec:    5,
			MaxWaitMs:         100,
			CommitIntervalMs:  100,
			SchemaRegistryURL: schemaRegistry.URL,
		},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		notifyUseCaseFunc(func(_ context.Context, cmd botcommand.NotifyLinkUpdateCommand) error {
			handled <- cmd

			return nil
		}),
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, consumer.Close())
	})

	consumerCtx, stopConsumer := context.WithCancel(ctx)
	defer stopConsumer()

	consumerDone := make(chan error, 1)
	go func() {
		consumerDone <- consumer.Run(consumerCtx)
	}()

	sender, err := botkafka.NewSender(&scrapperconfig.BotKafkaConfig{
		Brokers:           brokers,
		EventTopics:       map[string]string{contracts.LinkUpdateEventType.String(): topic},
		ClientID:          "scrapper-link-updates-e2e-producer",
		DialTimeoutSec:    5,
		WriteTimeoutSec:   5,
		BatchTimeoutMs:    10,
		RequiredAcks:      scrapperconfig.KafkaRequiredAcksAll,
		SchemaRegistryURL: schemaRegistry.URL,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sender.Close())
	})

	err = sender.SendLinkUpdate(ctx, scrapperports.LinkUpdate{
		ID:      domain.LinkID(42),
		LinkURL: "https://example.com/articles/42",
		Message: "link changed",
		ChatIDs: []domain.ChatID{
			domain.ChatID(1001),
			domain.ChatID(1002),
		},
	})
	require.NoError(t, err)

	select {
	case cmd := <-handled:
		assert.Equal(t, "link changed", cmd.Message)
		assert.Equal(t, []domain.ChatID{domain.ChatID(1001), domain.ChatID(1002)}, cmd.ChatIDs)
	case <-ctx.Done():
		t.Fatal("timed out waiting for kafka notification")
	}

	stopConsumer()

	select {
	case err := <-consumerDone:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for kafka consumer shutdown")
	}
}

type notifyUseCaseFunc func(ctx context.Context, cmd botcommand.NotifyLinkUpdateCommand) error

func (fn notifyUseCaseFunc) Handle(ctx context.Context, cmd botcommand.NotifyLinkUpdateCommand) error {
	return fn(ctx, cmd)
}

func createKafkaTopic(t *testing.T, ctx context.Context, broker, topic string) {
	t.Helper()

	conn, err := segmentio.DialContext(ctx, "tcp", broker)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, conn.Close())
	}()

	err = conn.CreateTopics(segmentio.TopicConfig{
		Topic:             topic,
		NumPartitions:     1,
		ReplicationFactor: 1,
	})
	require.NoError(t, err)
}

func newTestSchemaRegistryServer(topic string) *httptest.Server {
	const schemaID uint32 = 101
	subjectPath := fmt.Sprintf("/subjects/%s-value/versions", topic)
	schemaPath := fmt.Sprintf("/schemas/ids/%d", schemaID)

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/subjects":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("[]"))
		case r.Method == http.MethodPost && r.URL.Path == subjectPath:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				ID uint32 `json:"id"`
			}{
				ID: schemaID,
			})
		case r.Method == http.MethodGet && r.URL.Path == schemaPath:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				Schema string `json:"schema"`
			}{
				Schema: avroschema.LinkUpdateEventSchema,
			})
		default:
			http.NotFound(w, r)
		}
	}))
}
