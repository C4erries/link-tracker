package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	config "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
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
	t.Run("loads defaults when file is missing", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.Config{
			API: config.APIConfig{
				Transport: config.DefaultAPITransport,
			},
			HTTP: config.HTTPConfig{
				Addr:      config.DefaultHTTPAddr,
				RateLimit: defaultRateLimit(),
			},
			GRPC: config.GRPCConfig{
				Addr: config.DefaultGRPCAddr,
			},
			Bot: config.BotConfig{
				Notifications: config.BotNotificationsConfig{
					Transport:  config.DefaultBotNotificationsTransport,
					TimeoutSec: config.DefaultBotTimeoutSec,
					HTTP: config.BotHTTPConfig{
						BaseURL: config.DefaultBotBaseURL,
					},
					GRPC: config.BotGRPCConfig{
						Target: config.DefaultBotNotificationsGRPCTarget,
					},
					Kafka: config.BotKafkaConfig{
						Brokers: []string{"localhost:9092"},
						EventTopics: map[string]string{
							"link-update": config.DefaultBotKafkaTopic,
						},
						ClientID:          config.DefaultBotKafkaClientID,
						DialTimeoutSec:    config.DefaultBotKafkaDialTimeoutSec,
						WriteTimeoutSec:   config.DefaultBotKafkaWriteTimeoutSec,
						BatchTimeoutMs:    config.DefaultBotKafkaBatchTimeoutMs,
						RequiredAcks:      config.DefaultBotKafkaRequiredAcks,
						SchemaRegistryURL: config.DefaultBotKafkaSchemaRegistryURL,
					},
				},
			},
			AIAgent: config.AIAgentConfig{
				Enabled:           config.DefaultAIAgentEnabled,
				Topic:             config.DefaultAIAgentTopic,
				ClientID:          config.DefaultAIAgentClientID,
				DialTimeoutSec:    config.DefaultAIAgentDialTimeoutSec,
				WriteTimeoutSec:   config.DefaultAIAgentWriteTimeoutSec,
				BatchTimeoutMs:    config.DefaultAIAgentBatchTimeoutMs,
				RequiredAcks:      config.DefaultAIAgentRequiredAcks,
				SchemaRegistryURL: config.DefaultAIAgentSchemaRegistryURL,
			},
			Metadata: config.MetadataConfig{
				TimeoutSec: config.DefaultMetadataTimeoutSec,
			},
			Scheduler: config.SchedulerConfig{
				CheckIntervalSec: config.DefaultCheckIntervalSec,
				BatchSize:        config.DefaultBatchSize,
				Workers:          config.DefaultWorkers,
				Outbox: config.OutboxConfig{
					PollIntervalMs:   config.DefaultOutboxPollIntervalMs,
					BatchSize:        config.DefaultOutboxBatchSize,
					PublishBatchSize: config.DefaultOutboxPublishBatchSize,
					Workers:          config.DefaultOutboxWorkers,
					ReserveTTLSec:    config.DefaultOutboxReserveTTLSec,
					MaxAttempts:      config.DefaultOutboxMaxAttempts,
					InitialBackoffMs: config.DefaultOutboxInitialBackoffMs,
					MaxBackoffMs:     config.DefaultOutboxMaxBackoffMs,
				},
			},
			DB: config.DBConfig{
				AccessType: config.DefaultDBAccessType,
				Postgres: config.PostgresConfig{
					Port:    config.DefaultPostgresPort,
					SSLMode: config.DefaultPostgresSSLMode,
				},
			},
			Reliability: defaultReliability(),
		}, got)
	})

	t.Run("env overrides yaml", func(t *testing.T) {
		configFilePath := filepath.Join(t.TempDir(), "scrapper.yaml")
		writeFile(t, configFilePath, `
api:
  transport: grpc
http:
  addr: ":9101"
bot:
  notifications:
    transport: http
    http:
      base_url: http://localhost:9090
    timeout_sec: 4
metadata:
  timeout_sec: 8
  github:
    base_url: https://api.github.com
    token: yaml-token
  stackoverflow:
    base_url: https://api.stackexchange.com/2.3
scheduler:
  check_interval_sec: 33
  batch_size: 120
  workers: 6
  outbox:
    poll_interval_ms: 300
    batch_size: 42
    publish_batch_size: 21
    workers: 3
    reserve_ttl_sec: 15
    max_attempts: 7
    initial_backoff_ms: 150
    max_backoff_ms: 1200
`)

		t.Setenv(config.ConfigPathEnvKey, configFilePath)
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TIMEOUT_SEC", "12")
		t.Setenv("APP_SCRAPPER_METADATA_GITHUB_TOKEN", "env-token")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.Config{
			API: config.APIConfig{
				Transport: config.TransportGRPC,
			},
			HTTP: config.HTTPConfig{
				Addr:      ":9101",
				RateLimit: defaultRateLimit(),
			},
			GRPC: config.GRPCConfig{
				Addr: config.DefaultGRPCAddr,
			},
			Bot: config.BotConfig{
				Notifications: config.BotNotificationsConfig{
					Transport:  config.TransportHTTP,
					TimeoutSec: 12,
					HTTP: config.BotHTTPConfig{
						BaseURL: "http://localhost:9090",
					},
					GRPC: config.BotGRPCConfig{
						Target: config.DefaultBotNotificationsGRPCTarget,
					},
					Kafka: config.BotKafkaConfig{
						EventTopics: map[string]string{
							"link-update": config.DefaultBotKafkaTopic,
						},
						ClientID:          config.DefaultBotKafkaClientID,
						DialTimeoutSec:    config.DefaultBotKafkaDialTimeoutSec,
						WriteTimeoutSec:   config.DefaultBotKafkaWriteTimeoutSec,
						BatchTimeoutMs:    config.DefaultBotKafkaBatchTimeoutMs,
						RequiredAcks:      config.DefaultBotKafkaRequiredAcks,
						SchemaRegistryURL: config.DefaultBotKafkaSchemaRegistryURL,
					},
				},
			},
			AIAgent: config.AIAgentConfig{
				Enabled:           config.DefaultAIAgentEnabled,
				Topic:             config.DefaultAIAgentTopic,
				ClientID:          config.DefaultAIAgentClientID,
				DialTimeoutSec:    config.DefaultAIAgentDialTimeoutSec,
				WriteTimeoutSec:   config.DefaultAIAgentWriteTimeoutSec,
				BatchTimeoutMs:    config.DefaultAIAgentBatchTimeoutMs,
				RequiredAcks:      config.DefaultAIAgentRequiredAcks,
				SchemaRegistryURL: config.DefaultAIAgentSchemaRegistryURL,
			},
			Metadata: config.MetadataConfig{
				TimeoutSec: 8,
				GitHub: config.GitHubMetadataConfig{
					BaseURL: "https://api.github.com",
					Token:   "env-token",
				},
				StackOverflow: config.StackOverflowConfig{
					BaseURL: "https://api.stackexchange.com/2.3",
				},
			},
			Scheduler: config.SchedulerConfig{
				CheckIntervalSec: 33,
				BatchSize:        120,
				Workers:          6,
				Outbox: config.OutboxConfig{
					PollIntervalMs:   300,
					BatchSize:        42,
					PublishBatchSize: 21,
					Workers:          3,
					ReserveTTLSec:    15,
					MaxAttempts:      7,
					InitialBackoffMs: 150,
					MaxBackoffMs:     1200,
				},
			},
			DB: config.DBConfig{
				AccessType: config.DefaultDBAccessType,
				Postgres: config.PostgresConfig{
					Port:    config.DefaultPostgresPort,
					SSLMode: config.DefaultPostgresSSLMode,
				},
			},
			Reliability: defaultReliability(),
		}, got)
	})

	t.Run("invalid interval returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")
		t.Setenv("APP_SCRAPPER_SCHEDULER_CHECK_INTERVAL_SEC", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "scheduler.check_interval_sec must be greater than zero")
	})

	t.Run("invalid batch size returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")
		t.Setenv("APP_SCRAPPER_SCHEDULER_BATCH_SIZE", "49")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "scheduler.batch_size must be between 50 and 500")
	})

	t.Run("invalid client side cache ttl returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")
		t.Setenv("APP_SCRAPPER_CACHE_ENABLED", "true")
		t.Setenv("APP_SCRAPPER_CACHE_VALKEY_ADDRS", "localhost:6379")
		t.Setenv("APP_SCRAPPER_CACHE_VALKEY_TTL_SEC", "60")
		t.Setenv("APP_SCRAPPER_CACHE_VALKEY_CLIENT_SIDE_ENABLED", "true")
		t.Setenv("APP_SCRAPPER_CACHE_VALKEY_CLIENT_SIDE_TTL_SEC", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cache.valkey.client_side.ttl_sec must be greater than zero")
	})

	t.Run("invalid workers returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")
		t.Setenv("APP_SCRAPPER_SCHEDULER_WORKERS", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "scheduler.workers must be greater than zero")
	})

	t.Run("invalid outbox backoff returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT", "outbox")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")
		t.Setenv("APP_SCRAPPER_SCHEDULER_OUTBOX_INITIAL_BACKOFF_MS", "500")
		t.Setenv("APP_SCRAPPER_SCHEDULER_OUTBOX_MAX_BACKOFF_MS", "100")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "scheduler.outbox.max_backoff_ms must be greater than or equal to initial_backoff_ms")
	})

	t.Run("inactive outbox transport skips outbox settings validation", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT", "http")
		t.Setenv("APP_SCRAPPER_SCHEDULER_OUTBOX_INITIAL_BACKOFF_MS", "500")
		t.Setenv("APP_SCRAPPER_SCHEDULER_OUTBOX_MAX_BACKOFF_MS", "100")

		_, err := config.Load()
		require.NoError(t, err)
	})

	t.Run("api grpc transport requires grpc addr", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_API_TRANSPORT", "grpc")
		t.Setenv("APP_SCRAPPER_GRPC_ADDR", "   ")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "grpc.addr is required")
	})

	t.Run("bot notifications grpc transport requires grpc target", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT", "grpc")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_GRPC_TARGET", "   ")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bot.notifications.grpc.target is required")
	})

	t.Run("api and bot notification transports are configured independently", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_API_TRANSPORT", "http")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT", "grpc")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_GRPC_TARGET", "localhost:9090")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.TransportHTTP, got.API.Transport)
		assert.Equal(t, config.TransportGRPC, got.Bot.Notifications.Transport)
	})

	t.Run("bot notifications kafka transport requires brokers", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT", "kafka")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", " ,  ")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bot.notifications.kafka.brokers is required")
	})

	t.Run("bot notifications kafka transport validates kafka settings", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT", "kafka")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092, localhost:9093")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BATCH_TIMEOUT_MS", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bot.notifications.kafka.batch_timeout_ms must be greater than zero")
	})

	t.Run("bot notifications kafka transport validates required acks", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT", "kafka")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_REQUIRED_ACKS", "none")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bot.notifications.kafka.required_acks must be either")
	})

	t.Run("bot notifications outbox transport validates kafka settings", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT", "outbox")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.TransportOutbox, got.Bot.Notifications.Transport)
		assert.Equal(t, []string{"localhost:9092"}, got.Bot.Notifications.Kafka.Brokers)
	})

	t.Run("bot notifications kafka transport is loaded independently", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_API_TRANSPORT", "http")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT", "kafka")
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092, localhost:9093")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.TransportHTTP, got.API.Transport)
		assert.Equal(t, config.TransportKafka, got.Bot.Notifications.Transport)
		assert.Equal(t, []string{"localhost:9092", "localhost:9093"}, got.Bot.Notifications.Kafka.Brokers)
		assert.Equal(
			t,
			map[string]string{"link-update": config.DefaultBotKafkaTopic},
			got.Bot.Notifications.Kafka.EventTopics,
		)
		assert.Equal(t, config.KafkaRequiredAcksOne, got.Bot.Notifications.Kafka.RequiredAcks)
	})

	t.Run("kafka event topics are normalized by config", func(t *testing.T) {
		configFilePath := filepath.Join(t.TempDir(), "scrapper.yaml")
		writeFile(t, configFilePath, `
bot:
  notifications:
    transport: kafka
    kafka:
      brokers:
        - "localhost:9092"
      event_topics:
        " link-update ": " link.updates "
        another-event: "another.events"
`)

		t.Setenv(config.ConfigPathEnvKey, configFilePath)

		got, err := config.Load()
		require.NoError(t, err)

		wantTopics := map[string]string{
			"link-update":   "link.updates",
			"another-event": "another.events",
		}
		assert.Equal(t, wantTopics, got.Bot.Notifications.Kafka.EventTopics)
	})

	t.Run("sql access type requires postgres config", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_NOTIFICATIONS_KAFKA_BROKERS", "localhost:9092")
		t.Setenv("APP_SCRAPPER_DB_ACCESS_TYPE", "sql")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db.postgres.host is required")
	})
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()

	err := os.WriteFile(path, []byte(body), 0o600)
	require.NoError(t, err)
}
