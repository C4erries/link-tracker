package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	config "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

func defaultReliability() reliability.Config {
	return reliability.Config{
		TimeoutMs: config.DefaultReliabilityTimeoutMs,
		Retry: reliability.RetryConfig{
			Attempts:          config.DefaultReliabilityRetryAttempts,
			DelayMs:           config.DefaultReliabilityRetryDelayMs,
			Backoff:           config.DefaultReliabilityRetryBackoff,
			MaxDelayMs:        config.DefaultReliabilityRetryMaxDelayMs,
			RetryableStatuses: config.DefaultReliabilityRetryStatuses(),
		},
		CircuitBreaker: reliability.CircuitBreakerConfig{
			Enabled:              config.DefaultReliabilityCBEnabled,
			Name:                 config.DefaultReliabilityCBName,
			SlidingWindowMs:      config.DefaultReliabilityCBSlidingWindowMs,
			MinimumCalls:         config.DefaultReliabilityCBMinimumCalls,
			FailureRateThreshold: config.DefaultReliabilityCBFailureRate,
			OpenStateTimeoutMs:   config.DefaultReliabilityCBOpenStateTimeoutMs,
			HalfOpenMaxCalls:     config.DefaultReliabilityCBHalfOpenMaxCalls,
		},
	}
}

func defaultRateLimit() config.RateLimitConfig {
	return config.RateLimitConfig{
		Enabled:           config.DefaultRateLimitEnabled,
		RPS:               config.DefaultRateLimitRPS,
		Burst:             config.DefaultRateLimitBurst,
		MaxIPs:            config.DefaultRateLimitMaxIPs,
		TrustForwardedFor: config.DefaultRateLimitTrustForwardedFor,
	}
}

func TestLoad(t *testing.T) {
	t.Run("telegram token is required", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "app_bot_telegram_token is required")
	})

	t.Run("loads from env with defaults", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token-1")
		t.Setenv("APP_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.Config{
			Telegram: config.TelegramConfig{
				Enabled:        config.DefaultTelegramEnabled,
				Token:          "token-1",
				PollTimeoutSec: config.DefaultPollTimeoutSec,
			},
			HTTP: config.HTTPConfig{
				Addr:      config.DefaultHTTPAddr,
				RateLimit: defaultRateLimit(),
			},
			GRPC: config.GRPCConfig{
				Addr: config.DefaultGRPCAddr,
			},
			Scrapper: config.ScrapperConfig{
				Transport:  config.DefaultScrapperTransport,
				TimeoutSec: config.DefaultScrapperTimeoutSec,
				HTTP: config.ScrapperHTTPConfig{
					BaseURL: config.DefaultScrapperBaseURL,
				},
				GRPC: config.ScrapperGRPCConfig{
					Target: config.DefaultScrapperGRPCTarget,
				},
			},
			Reliability: defaultReliability(),
			Metrics:     config.MetricsConfig{Addr: config.DefaultMetricsAddr},
			Storage: config.StorageConfig{
				Session: config.SessionStorageConfig{
					TTL:     config.DefaultSessionTTL,
					MaxSize: config.DefaultSessionMaxSize,
				},
			},
			Notifications: config.NotificationsConfig{
				Transport: config.DefaultNotificationsTransport,
				Kafka: config.NotificationsKafkaConfig{
					Brokers:           []string{"localhost:9092"},
					Topic:             config.DefaultNotificationsKafkaTopic,
					GroupID:           config.DefaultNotificationsKafkaGroupID,
					ClientID:          config.DefaultNotificationsKafkaClientID,
					DialTimeoutSec:    config.DefaultNotificationsKafkaDialTimeoutSec,
					MaxWaitMs:         config.DefaultNotificationsKafkaMaxWaitMs,
					CommitIntervalMs:  config.DefaultNotificationsKafkaCommitIntervalMs,
					RetryAttempts:     config.DefaultNotificationsKafkaRetryAttempts,
					InitialBackoffMs:  config.DefaultNotificationsKafkaInitialBackoffMs,
					MaxBackoffMs:      config.DefaultNotificationsKafkaMaxBackoffMs,
					DLQTopic:          config.DefaultNotificationsKafkaDLQTopic,
					SchemaRegistryURL: config.DefaultNotificationsKafkaSchemaRegistryURL,
				},
			},
		}, got)
	})

	t.Run("env overrides yaml", func(t *testing.T) {
		configFilePath := filepath.Join(t.TempDir(), "bot.yaml")
		writeFile(t, configFilePath, `
telegram:
  token: yaml-token
  poll_timeout_sec: 40
scrapper:
  transport: grpc
  http:
    base_url: http://localhost:9010
  timeout_sec: 9
notifications:
  transport: http
http:
  addr: ":9100"
`)

		t.Setenv(config.ConfigPathEnvKey, configFilePath)
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "env-token")
		t.Setenv("APP_BOT_TELEGRAM_POLL_TIMEOUT_SEC", "12")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.Config{
			Telegram: config.TelegramConfig{
				Enabled:        config.DefaultTelegramEnabled,
				Token:          "env-token",
				PollTimeoutSec: 12,
			},
			HTTP: config.HTTPConfig{
				Addr:      ":9100",
				RateLimit: defaultRateLimit(),
			},
			GRPC: config.GRPCConfig{
				Addr: config.DefaultGRPCAddr,
			},
			Scrapper: config.ScrapperConfig{
				Transport:  config.TransportGRPC,
				TimeoutSec: 9,
				HTTP: config.ScrapperHTTPConfig{
					BaseURL: "http://localhost:9010",
				},
				GRPC: config.ScrapperGRPCConfig{
					Target: config.DefaultScrapperGRPCTarget,
				},
			},
			Storage: config.StorageConfig{
				Session: config.SessionStorageConfig{
					TTL:     config.DefaultSessionTTL,
					MaxSize: config.DefaultSessionMaxSize,
				},
			},
			Notifications: config.NotificationsConfig{
				Transport: config.TransportHTTP,
				Kafka: config.NotificationsKafkaConfig{
					Topic:             config.DefaultNotificationsKafkaTopic,
					GroupID:           config.DefaultNotificationsKafkaGroupID,
					ClientID:          config.DefaultNotificationsKafkaClientID,
					DialTimeoutSec:    config.DefaultNotificationsKafkaDialTimeoutSec,
					MaxWaitMs:         config.DefaultNotificationsKafkaMaxWaitMs,
					CommitIntervalMs:  config.DefaultNotificationsKafkaCommitIntervalMs,
					RetryAttempts:     config.DefaultNotificationsKafkaRetryAttempts,
					InitialBackoffMs:  config.DefaultNotificationsKafkaInitialBackoffMs,
					MaxBackoffMs:      config.DefaultNotificationsKafkaMaxBackoffMs,
					DLQTopic:          config.DefaultNotificationsKafkaDLQTopic,
					SchemaRegistryURL: config.DefaultNotificationsKafkaSchemaRegistryURL,
				},
			},
			Reliability: defaultReliability(),
			Metrics:     config.MetricsConfig{Addr: config.DefaultMetricsAddr},
		}, got)
	})

	t.Run("invalid env number returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_TELEGRAM_POLL_TIMEOUT_SEC", "abc")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unmarshal bot config")
	})

	t.Run("scrapper grpc transport requires grpc target", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_SCRAPPER_TRANSPORT", "grpc")
		t.Setenv("APP_BOT_SCRAPPER_GRPC_TARGET", "   ")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "scrapper.grpc.target is required")
	})

	t.Run("notifications grpc transport requires grpc addr", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_NOTIFICATIONS_TRANSPORT", "grpc")
		t.Setenv("APP_BOT_GRPC_ADDR", "   ")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "grpc.addr is required")
	})

	t.Run("scrapper and notifications transports are configured independently", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_SCRAPPER_TRANSPORT", "grpc")
		t.Setenv("APP_BOT_SCRAPPER_GRPC_TARGET", "localhost:8091")
		t.Setenv("APP_BOT_NOTIFICATIONS_TRANSPORT", "http")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.TransportGRPC, got.Scrapper.Transport)
		assert.Equal(t, config.TransportHTTP, got.Notifications.Transport)
	})

	t.Run("notifications kafka transport requires brokers", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_NOTIFICATIONS_TRANSPORT", "kafka")
		t.Setenv("APP_BOT_NOTIFICATIONS_KAFKA_BROKERS", " , ")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "notifications.kafka.brokers is required")
	})

	t.Run("notifications kafka transport validates consumer settings", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_NOTIFICATIONS_TRANSPORT", "kafka")
		t.Setenv("APP_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092, localhost:9093")
		t.Setenv("APP_BOT_NOTIFICATIONS_KAFKA_COMMIT_INTERVAL_MS", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "notifications.kafka.commit_interval_ms must be greater than zero")
	})

	t.Run("notifications kafka transport validates backoff settings", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_NOTIFICATIONS_TRANSPORT", "kafka")
		t.Setenv("APP_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")
		t.Setenv("APP_BOT_NOTIFICATIONS_KAFKA_INITIAL_BACKOFF_MS", "3000")
		t.Setenv("APP_BOT_NOTIFICATIONS_KAFKA_MAX_BACKOFF_MS", "1000")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "notifications.kafka.max_backoff_ms must be greater than or equal")
	})

	t.Run("notifications kafka transport is loaded independently", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_SCRAPPER_TRANSPORT", "grpc")
		t.Setenv("APP_BOT_SCRAPPER_GRPC_TARGET", "localhost:8091")
		t.Setenv("APP_BOT_NOTIFICATIONS_TRANSPORT", "kafka")
		t.Setenv("APP_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092, localhost:9093")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.TransportGRPC, got.Scrapper.Transport)
		assert.Equal(t, config.TransportKafka, got.Notifications.Transport)
		assert.Equal(t, []string{"localhost:9092", "localhost:9093"}, got.Notifications.Kafka.Brokers)
		assert.Equal(t, config.DefaultNotificationsKafkaTopic, got.Notifications.Kafka.Topic)
		assert.Equal(t, config.DefaultNotificationsKafkaGroupID, got.Notifications.Kafka.GroupID)
	})

	t.Run("token is optional when telegram is disabled", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_ENABLED", "false")
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "")
		t.Setenv("APP_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")

		_, err := config.Load()
		require.NoError(t, err)
	})
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()

	err := os.WriteFile(path, []byte(body), 0o600)
	require.NoError(t, err)
}
