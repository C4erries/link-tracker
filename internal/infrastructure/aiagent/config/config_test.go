package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	config "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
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

func minimalEnv(t *testing.T) {
	t.Helper()
	t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
	t.Setenv("APP_AI_AGENT_KAFKA_IN_BROKERS", "localhost:9092")
	t.Setenv("APP_AI_AGENT_KAFKA_OUT_BROKERS", "localhost:9092")
	t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_TOKEN", "yandex-token")
	t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_MODEL_URI", "gpt://test-folder/yandexgpt-lite")
}

func TestLoad(t *testing.T) {
	t.Run("yandex token is required", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_AI_AGENT_KAFKA_IN_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_KAFKA_OUT_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_DEFAULT_PROVIDER", "yandex")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_MODEL_URI", "gpt://test-folder/yandexgpt-lite")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_TOKEN", "")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "summarization.yandex.token is required")
	})

	t.Run("loads from env with defaults", func(t *testing.T) {
		minimalEnv(t)

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.Config{
			Kafka: config.KafkaConfig{
				In: config.KafkaInConfig{
					Brokers:           []string{"localhost:9092"},
					Topic:             config.DefaultKafkaInTopic,
					GroupID:           config.DefaultKafkaInGroupID,
					ClientID:          config.DefaultKafkaInClientID,
					DialTimeoutSec:    config.DefaultKafkaInDialTimeoutSec,
					MaxWaitMs:         config.DefaultKafkaInMaxWaitMs,
					CommitIntervalMs:  config.DefaultKafkaInCommitIntervalMs,
					RetryAttempts:     config.DefaultKafkaInRetryAttempts,
					InitialBackoffMs:  config.DefaultKafkaInInitialBackoffMs,
					MaxBackoffMs:      config.DefaultKafkaInMaxBackoffMs,
					DLQTopic:          config.DefaultKafkaInDLQTopic,
					SchemaRegistryURL: config.DefaultKafkaInSchemaRegistryURL,
				},
				Out: config.KafkaOutConfig{
					Brokers:           []string{"localhost:9092"},
					Topic:             config.DefaultKafkaOutTopic,
					ClientID:          config.DefaultKafkaOutClientID,
					DialTimeoutSec:    config.DefaultKafkaOutDialTimeoutSec,
					WriteTimeoutSec:   config.DefaultKafkaOutWriteTimeoutSec,
					BatchTimeoutMs:    config.DefaultKafkaOutBatchTimeoutMs,
					RequiredAcks:      config.DefaultKafkaOutRequiredAcks,
					SchemaRegistryURL: config.DefaultKafkaOutSchemaRegistryURL,
				},
			},
			Filtering: config.FilteringConfig{
				MinLength: config.DefaultFilteringMinLength,
			},
			Summarization: config.SummarizationConfig{
				Threshold: config.DefaultSummarizationThreshold,
				Default: config.SourceSummarizerConfig{
					Provider: config.DefaultSummarizerProvider,
					Prompt:   config.DefaultSummarizationPrompt,
				},
				Yandex: config.YandexConfig{
					BaseURL:     config.DefaultYandexBaseURL,
					ModelURI:    "gpt://test-folder/yandexgpt-lite",
					Token:       "yandex-token",
					Temperature: config.DefaultYandexTemperature,
				},
				Gemini: config.GeminiConfig{
					BaseURL:     config.DefaultGeminiBaseURL,
					Model:       config.DefaultGeminiModel,
					Temperature: config.DefaultGeminiTemperature,
				},
			},
			Prioritization: config.PrioritizationConfig{},
			Grouping: config.GroupingConfig{
				WindowMs: config.DefaultGroupingWindowMs,
				MaxSize:  config.DefaultGroupingMaxSize,
			},
			Cache: config.CacheConfig{
				Enabled: config.DefaultCacheEnabled,
				Valkey: config.ValkeyConfig{
					TTLSec: config.DefaultCacheTTLSec,
				},
			},
			Reliability: defaultReliability(),
		}, got)
	})

	t.Run("env overrides yaml", func(t *testing.T) {
		configFilePath := filepath.Join(t.TempDir(), "ai-agent.yaml")
		writeFile(t, configFilePath, `
kafka:
  in:
    brokers: ["localhost:9093"]
    topic: "link.raw-updates-test"
    group_id: "test-group"
    client_id: "test-consumer"
  out:
    brokers: ["localhost:9093"]
    topic: "link.processed-updates-test"
    client_id: "test-producer"
filtering:
  min_length: 50
summarization:
  threshold: 1000
  yandex:
    token: yaml-token
    model_uri: "gpt://yaml-folder/yandexgpt-lite"
`)

		t.Setenv(config.ConfigPathEnvKey, configFilePath)
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_TOKEN", "env-token")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_MODEL_URI", "gpt://env-folder/yandexgpt-lite")
		t.Setenv("APP_AI_AGENT_FILTERING_MIN_LENGTH", "75")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, "env-token", got.Summarization.Yandex.Token)
		assert.Equal(t, 75, got.Filtering.MinLength)
		assert.Equal(t, "link.raw-updates-test", got.Kafka.In.Topic)
		assert.Equal(t, []string{"localhost:9093"}, got.Kafka.In.Brokers)
		assert.Equal(t, 1000, got.Summarization.Threshold)
	})

	t.Run("invalid env number returns error", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_KAFKA_IN_DIAL_TIMEOUT_SEC", "abc")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unmarshal ai-agent config")
	})

	t.Run("kafka in brokers required", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_AI_AGENT_KAFKA_IN_BROKERS", " , ")
		t.Setenv("APP_AI_AGENT_KAFKA_OUT_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_TOKEN", "yandex-token")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_MODEL_URI", "gpt://test-folder/yandexgpt-lite")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "kafka.in.brokers is required")
	})

	t.Run("kafka out brokers required", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_AI_AGENT_KAFKA_IN_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_KAFKA_OUT_BROKERS", "  ")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_TOKEN", "yandex-token")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_YANDEX_MODEL_URI", "gpt://test-folder/yandexgpt-lite")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "kafka.out.brokers is required")
	})

	t.Run("kafka in max_backoff_ms must be >= initial_backoff_ms", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_KAFKA_IN_INITIAL_BACKOFF_MS", "3000")
		t.Setenv("APP_AI_AGENT_KAFKA_IN_MAX_BACKOFF_MS", "1000")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "kafka.in.max_backoff_ms must be greater than or equal to initial_backoff_ms")
	})

	t.Run("kafka out required_acks must be valid", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_KAFKA_OUT_REQUIRED_ACKS", "invalid")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "kafka.out.required_acks must be one of")
	})

	t.Run("cache valkey ttl_sec must be positive when enabled", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_CACHE_ENABLED", "true")
		t.Setenv("APP_AI_AGENT_CACHE_VALKEY_TTL_SEC", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cache.valkey.ttl_sec must be greater than zero")
	})

	t.Run("cache ttl_sec not validated when cache disabled", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_CACHE_ENABLED", "false")
		t.Setenv("APP_AI_AGENT_CACHE_VALKEY_TTL_SEC", "0")

		_, err := config.Load()
		require.NoError(t, err)
	})

	t.Run("kafka in commit_interval_ms must be positive", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_KAFKA_IN_COMMIT_INTERVAL_MS", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "kafka.in.commit_interval_ms must be greater than zero")
	})

	t.Run("brokers are trimmed and blank entries removed", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_KAFKA_IN_BROKERS", " localhost:9092 , localhost:9093 ")
		t.Setenv("APP_AI_AGENT_KAFKA_OUT_BROKERS", "localhost:9092")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, []string{"localhost:9092", "localhost:9093"}, got.Kafka.In.Brokers)
	})

	t.Run("provider=gemini requires gemini token", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_AI_AGENT_KAFKA_IN_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_KAFKA_OUT_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_DEFAULT_PROVIDER", "gemini")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "summarization.gemini.token is required")
	})

	t.Run("provider=gemini OK with token, yandex block not required", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_AI_AGENT_KAFKA_IN_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_KAFKA_OUT_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_DEFAULT_PROVIDER", "gemini")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_GEMINI_TOKEN", "gemini-key")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.ProviderGemini, got.Summarization.Default.Provider)
		assert.Equal(t, "gemini-key", got.Summarization.Gemini.Token)
	})

	t.Run("unknown provider rejected", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_AI_AGENT_KAFKA_IN_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_KAFKA_OUT_BROKERS", "localhost:9092")
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_DEFAULT_PROVIDER", "bogus")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "summarization provider must be")
	})

	t.Run("summarization threshold must be positive", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_SUMMARIZATION_THRESHOLD", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "summarization.threshold must be greater than zero")
	})

	t.Run("prioritization and grouping loaded from yaml", func(t *testing.T) {
		configFilePath := filepath.Join(t.TempDir(), "ai-agent.yaml")
		writeFile(t, configFilePath, `
kafka:
  in:
    brokers: ["localhost:9092"]
  out:
    brokers: ["localhost:9092"]
prioritization:
  high-keywords: [critical, urgent]
  low-keywords:  [docs, chore]
grouping:
  window-ms: 5000
  max-size: 10
`)
		t.Setenv(config.ConfigPathEnvKey, configFilePath)

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, []string{"critical", "urgent"}, got.Prioritization.HighKeywords)
		assert.Equal(t, []string{"docs", "chore"}, got.Prioritization.LowKeywords)
		assert.Equal(t, 5000, got.Grouping.WindowMs)
		assert.Equal(t, 10, got.Grouping.MaxSize)
	})

	t.Run("grouping max-size negative is rejected", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_GROUPING_MAX-SIZE", "-1")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "grouping.max-size must be >= 0")
	})

	t.Run("grouping window-ms zero means passthrough", func(t *testing.T) {
		minimalEnv(t)
		t.Setenv("APP_AI_AGENT_GROUPING_WINDOW-MS", "0")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, 0, got.Grouping.WindowMs)
	})
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()

	err := os.WriteFile(path, []byte(body), 0o600)
	require.NoError(t, err)
}
