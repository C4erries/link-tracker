//go:build integration
// +build integration

package testcontainers_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tckafka "github.com/testcontainers/testcontainers-go/modules/kafka"

	botcommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	scrapperports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	botconfig "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	kafkain "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/kafka"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	scrapperconfig "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	bothttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/http"
	botkafka "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/kafka"
	botfallback "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/fallback"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

func newDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// E2E TC-2.1+TC-5.1: HTTP-bot падает с 5xx, retry исчерпывается → fallback публикует событие в Kafka.
func TestReliability_HTTPFailover_KafkaFallbackE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	kafkaContainer, err := tckafka.Run(ctx, kafkaE2EImage, tckafka.WithClusterID("link-tracker-rel-e2e"))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, testcontainers.TerminateContainer(kafkaContainer))
	})

	brokers, err := kafkaContainer.Brokers(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, brokers)

	topic := fmt.Sprintf("link.updates.rel.e2e.%d", time.Now().UnixNano())
	createKafkaTopic(t, ctx, brokers[0], topic)

	schemaRegistry := newTestSchemaRegistryServer(topic)
	t.Cleanup(schemaRegistry.Close)

	var botHits atomic.Int32
	botStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		botHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(botStub.Close)

	relCfg := reliability.Config{
		TimeoutMs: 500,
		Retry: reliability.RetryConfig{
			Attempts:          3,
			DelayMs:           20,
			Backoff:           reliability.BackoffConstant,
			RetryableStatuses: []int{500, 502, 503, 504, 429},
			LastErrorOnly:     true,
		},
		CircuitBreaker: reliability.CircuitBreakerConfig{Enabled: false},
	}
	httpClient, err := reliability.NewHTTPClient(relCfg, nil)
	require.NoError(t, err)

	httpSender, err := bothttp.NewSenderWithHTTPClient(botStub.URL, httpClient)
	require.NoError(t, err)

	kafkaSender, err := botkafka.NewSender(&scrapperconfig.BotKafkaConfig{
		Brokers:           brokers,
		EventTopics:       map[string]string{contracts.LinkUpdateEventType.String(): topic},
		ClientID:          "scrapper-rel-e2e-producer",
		DialTimeoutSec:    5,
		WriteTimeoutSec:   5,
		BatchTimeoutMs:    10,
		RequiredAcks:      scrapperconfig.KafkaRequiredAcksAll,
		SchemaRegistryURL: schemaRegistry.URL,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, kafkaSender.Close()) })

	sender, err := botfallback.NewSender(httpSender, kafkaSender, reliability.IsTransportError, newDiscardLogger())
	require.NoError(t, err)

	handled := make(chan botcommand.NotifyLinkUpdateCommand, 1)
	consumer, err := kafkain.NewConsumer(
		&botconfig.NotificationsKafkaConfig{
			Brokers:           brokers,
			Topic:             topic,
			GroupID:           "bot-rel-e2e",
			ClientID:          "bot-rel-e2e-consumer",
			DialTimeoutSec:    5,
			MaxWaitMs:         100,
			CommitIntervalMs:  100,
			SchemaRegistryURL: schemaRegistry.URL,
		},
		newDiscardLogger(),
		notifyUseCaseFunc(func(_ context.Context, cmd botcommand.NotifyLinkUpdateCommand) error {
			handled <- cmd
			return nil
		}),
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, consumer.Close()) })

	consumerCtx, stopConsumer := context.WithCancel(ctx)
	defer stopConsumer()

	consumerDone := make(chan error, 1)
	go func() { consumerDone <- consumer.Run(consumerCtx) }()

	err = sender.SendLinkUpdate(ctx, scrapperports.LinkUpdate{
		ID:      domain.LinkID(7),
		LinkURL: "https://example.com/articles/7",
		Message: "fallback fired",
		ChatIDs: []domain.ChatID{domain.ChatID(2001)},
	})
	require.NoError(t, err)

	require.GreaterOrEqual(t, botHits.Load(), int32(relCfg.Retry.Attempts),
		"primary HTTP sender must exhaust retries before fallback")

	select {
	case cmd := <-handled:
		assert.Equal(t, "fallback fired", cmd.Message)
		assert.Equal(t, []domain.ChatID{domain.ChatID(2001)}, cmd.ChatIDs)
	case <-ctx.Done():
		t.Fatal("timed out waiting for kafka fallback notification")
	}

	stopConsumer()

	select {
	case err := <-consumerDone:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for kafka consumer shutdown")
	}
}

// E2E TC-2.2: 4xx из bot не должен повторяться и НЕ должен триггерить fallback.
func TestReliability_HTTPNon5xx_NoFallbackE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	kafkaContainer, err := tckafka.Run(ctx, kafkaE2EImage, tckafka.WithClusterID("link-tracker-rel-e2e-4xx"))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, testcontainers.TerminateContainer(kafkaContainer))
	})

	brokers, err := kafkaContainer.Brokers(ctx)
	require.NoError(t, err)

	topic := fmt.Sprintf("link.updates.rel.e2e.4xx.%d", time.Now().UnixNano())
	createKafkaTopic(t, ctx, brokers[0], topic)

	schemaRegistry := newTestSchemaRegistryServer(topic)
	t.Cleanup(schemaRegistry.Close)

	var botHits atomic.Int32
	botStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		botHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"description":"bad request"}`)
	}))
	t.Cleanup(botStub.Close)

	relCfg := reliability.Config{
		TimeoutMs: 500,
		Retry: reliability.RetryConfig{
			Attempts:          3,
			DelayMs:           20,
			Backoff:           reliability.BackoffConstant,
			RetryableStatuses: []int{500, 502, 503, 504, 429},
			LastErrorOnly:     true,
		},
		CircuitBreaker: reliability.CircuitBreakerConfig{Enabled: false},
	}
	httpClient, err := reliability.NewHTTPClient(relCfg, nil)
	require.NoError(t, err)

	httpSender, err := bothttp.NewSenderWithHTTPClient(botStub.URL, httpClient)
	require.NoError(t, err)

	kafkaSender, err := botkafka.NewSender(&scrapperconfig.BotKafkaConfig{
		Brokers:           brokers,
		EventTopics:       map[string]string{contracts.LinkUpdateEventType.String(): topic},
		ClientID:          "scrapper-rel-e2e-4xx-producer",
		DialTimeoutSec:    5,
		WriteTimeoutSec:   5,
		BatchTimeoutMs:    10,
		RequiredAcks:      scrapperconfig.KafkaRequiredAcksAll,
		SchemaRegistryURL: schemaRegistry.URL,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, kafkaSender.Close()) })

	sender, err := botfallback.NewSender(httpSender, kafkaSender, reliability.IsTransportError, newDiscardLogger())
	require.NoError(t, err)

	err = sender.SendLinkUpdate(ctx, scrapperports.LinkUpdate{
		ID:      domain.LinkID(8),
		LinkURL: "https://example.com/articles/8",
		Message: "should not fallback",
		ChatIDs: []domain.ChatID{domain.ChatID(2002)},
	})
	require.Error(t, err, "primary 4xx must surface as error without falling back")
	require.ErrorIs(t, err, bothttp.ErrUnexpectedStatus)
	require.Equal(t, int32(1), botHits.Load(), "4xx must not be retried")
}
