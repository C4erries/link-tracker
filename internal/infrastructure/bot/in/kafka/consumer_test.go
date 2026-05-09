package kafkain_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	kafkain "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/kafka"
)

func TestNewConsumer(t *testing.T) {
	t.Run("creates consumer", func(t *testing.T) {
		consumer, err := kafkain.NewConsumer(validKafkaConfig(), discardLogger(), fakeNotifyUseCase{})
		require.NoError(t, err)
		require.NotNil(t, consumer)
		require.NoError(t, consumer.Close())
	})

	t.Run("requires config", func(t *testing.T) {
		consumer, err := kafkain.NewConsumer(nil, discardLogger(), fakeNotifyUseCase{})
		require.Error(t, err)
		assert.Nil(t, consumer)
		assert.Contains(t, err.Error(), "kafka config is nil")
	})

	t.Run("requires logger", func(t *testing.T) {
		consumer, err := kafkain.NewConsumer(validKafkaConfig(), nil, fakeNotifyUseCase{})
		require.Error(t, err)
		assert.Nil(t, consumer)
		assert.Contains(t, err.Error(), "logger is nil")
	})

	t.Run("requires usecase", func(t *testing.T) {
		consumer, err := kafkain.NewConsumer(validKafkaConfig(), discardLogger(), nil)
		require.Error(t, err)
		assert.Nil(t, consumer)
		assert.Contains(t, err.Error(), "notify link update use case required")
	})
}

func TestConsumerRun(t *testing.T) {
	t.Run("returns nil on canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		consumer, err := kafkain.NewConsumer(validKafkaConfig(), discardLogger(), fakeNotifyUseCase{})
		require.NoError(t, err)

		defer func() {
			require.NoError(t, consumer.Close())
		}()

		err = consumer.Run(ctx)
		require.NoError(t, err)
	})
}

type fakeNotifyUseCase struct{}

func (fakeNotifyUseCase) Handle(context.Context, command.NotifyLinkUpdateCommand) error {
	return errors.New("unexpected use case call")
}

func validKafkaConfig() *config.NotificationsKafkaConfig {
	return &config.NotificationsKafkaConfig{
		Brokers:           []string{"localhost:9092"},
		Topic:             "link.updates.test",
		GroupID:           "bot-link-updates-test",
		ClientID:          "bot-link-updates-test-consumer",
		DialTimeoutSec:    1,
		MaxWaitMs:         100,
		CommitIntervalMs:  100,
		SchemaRegistryURL: "http://localhost:8085",
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
