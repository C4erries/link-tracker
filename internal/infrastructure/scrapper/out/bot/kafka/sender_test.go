package botkafka_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	botkafka "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/kafka"
)

func TestNewSender(t *testing.T) {
	t.Run("creates sender with require one", func(t *testing.T) {
		sender, err := botkafka.NewSender(validKafkaConfig(config.KafkaRequiredAcksOne))
		require.NoError(t, err)
		require.NotNil(t, sender)
		require.NoError(t, sender.Close())
	})

	t.Run("creates sender with require all", func(t *testing.T) {
		sender, err := botkafka.NewSender(validKafkaConfig(config.KafkaRequiredAcksAll))
		require.NoError(t, err)
		require.NotNil(t, sender)
		require.NoError(t, sender.Close())
	})

	t.Run("requires config", func(t *testing.T) {
		sender, err := botkafka.NewSender(nil)
		require.Error(t, err)
		assert.Nil(t, sender)
		assert.Contains(t, err.Error(), "kafka config is nil")
	})
}

func TestSenderSendLinkUpdate(t *testing.T) {
	t.Run("validates update before writing", func(t *testing.T) {
		sender, err := botkafka.NewSender(validKafkaConfig(config.KafkaRequiredAcksOne))
		require.NoError(t, err)

		defer func() {
			require.NoError(t, sender.Close())
		}()

		err = sender.SendLinkUpdate(context.Background(), ports.LinkUpdate{
			ID:      domain.LinkID(42),
			LinkURL: "https://example.com/posts/1",
			Message: "updated",
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "update event validation")
	})
}

func validKafkaConfig(requiredAcks string) *config.BotKafkaConfig {
	return &config.BotKafkaConfig{
		Brokers:           []string{"localhost:9092"},
		EventTopics:       map[string]string{contracts.LinkUpdateEventType.String(): "link.updates.test"},
		ClientID:          "scrapper-link-updates-test-producer",
		DialTimeoutSec:    1,
		WriteTimeoutSec:   1,
		BatchTimeoutMs:    10,
		RequiredAcks:      requiredAcks,
		SchemaRegistryURL: "http://localhost:8085",
	}
}
