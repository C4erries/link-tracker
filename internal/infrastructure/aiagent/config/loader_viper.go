package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

var aiAgentConfigKeys = []string{
	"kafka.in.brokers",
	"kafka.in.topic",
	"kafka.in.group_id",
	"kafka.in.client_id",
	"kafka.in.dial_timeout_sec",
	"kafka.in.max_wait_ms",
	"kafka.in.commit_interval_ms",
	"kafka.in.retry_attempts",
	"kafka.in.initial_backoff_ms",
	"kafka.in.max_backoff_ms",
	"kafka.in.dlq_topic",
	"kafka.in.schema_registry_url",
	"kafka.out.brokers",
	"kafka.out.topic",
	"kafka.out.client_id",
	"kafka.out.dial_timeout_sec",
	"kafka.out.write_timeout_sec",
	"kafka.out.batch_timeout_ms",
	"kafka.out.required_acks",
	"kafka.out.schema_registry_url",
	"filtering.stop_words",
	"filtering.excluded_authors",
	"filtering.min_length",
	"prioritization.high-keywords",
	"prioritization.low-keywords",
	"grouping.window-ms",
	"grouping.max-size",
	"summarization.default.provider",
	"summarization.default.prompt",
	"summarization.threshold",
	"summarization.yandex.base_url",
	"summarization.yandex.model_uri",
	"summarization.yandex.token",
	"summarization.yandex.temperature",
	"summarization.gemini.base_url",
	"summarization.gemini.model",
	"summarization.gemini.token",
	"summarization.gemini.temperature",
	"cache.enabled",
	"cache.valkey.addrs",
	"cache.valkey.password",
	"cache.valkey.ttl_sec",
	"reliability.timeout_ms",
	"reliability.retry.attempts",
	"reliability.retry.delay_ms",
	"reliability.retry.backoff",
	"reliability.retry.max_delay_ms",
	"reliability.retry.retryable_statuses",
	"reliability.circuit_breaker.enabled",
	"reliability.circuit_breaker.name",
	"reliability.circuit_breaker.sliding_window_ms",
	"reliability.circuit_breaker.minimum_calls",
	"reliability.circuit_breaker.failure_rate_threshold",
	"reliability.circuit_breaker.open_state_timeout_ms",
	"reliability.circuit_breaker.half_open_max_calls",
}

func loadWithViper() (Config, error) {
	v := viper.New()

	setAIAgentDefaults(v)
	setAIAgentEnvBindings(v)

	if err := readConfigFileIfExists(v, ConfigPathEnvKey, DefaultConfigPath); err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal ai-agent config: %w", err)
	}

	return cfg, nil
}

func setAIAgentDefaults(v *viper.Viper) {
	setKafkaInDefaults(v)
	setKafkaOutDefaults(v)
	setSummarizationDefaults(v)
	setReliabilityDefaults(v)

	v.SetDefault("filtering.min_length", DefaultFilteringMinLength)
	v.SetDefault("grouping.window-ms", DefaultGroupingWindowMs)
	v.SetDefault("grouping.max-size", DefaultGroupingMaxSize)
	v.SetDefault("cache.enabled", DefaultCacheEnabled)
	v.SetDefault("cache.valkey.ttl_sec", DefaultCacheTTLSec)
}

func setKafkaInDefaults(v *viper.Viper) {
	v.SetDefault("kafka.in.topic", DefaultKafkaInTopic)
	v.SetDefault("kafka.in.group_id", DefaultKafkaInGroupID)
	v.SetDefault("kafka.in.client_id", DefaultKafkaInClientID)
	v.SetDefault("kafka.in.dial_timeout_sec", DefaultKafkaInDialTimeoutSec)
	v.SetDefault("kafka.in.max_wait_ms", DefaultKafkaInMaxWaitMs)
	v.SetDefault("kafka.in.commit_interval_ms", DefaultKafkaInCommitIntervalMs)
	v.SetDefault("kafka.in.retry_attempts", DefaultKafkaInRetryAttempts)
	v.SetDefault("kafka.in.initial_backoff_ms", DefaultKafkaInInitialBackoffMs)
	v.SetDefault("kafka.in.max_backoff_ms", DefaultKafkaInMaxBackoffMs)
	v.SetDefault("kafka.in.dlq_topic", DefaultKafkaInDLQTopic)
	v.SetDefault("kafka.in.schema_registry_url", DefaultKafkaInSchemaRegistryURL)
}

func setKafkaOutDefaults(v *viper.Viper) {
	v.SetDefault("kafka.out.topic", DefaultKafkaOutTopic)
	v.SetDefault("kafka.out.client_id", DefaultKafkaOutClientID)
	v.SetDefault("kafka.out.dial_timeout_sec", DefaultKafkaOutDialTimeoutSec)
	v.SetDefault("kafka.out.write_timeout_sec", DefaultKafkaOutWriteTimeoutSec)
	v.SetDefault("kafka.out.batch_timeout_ms", DefaultKafkaOutBatchTimeoutMs)
	v.SetDefault("kafka.out.required_acks", DefaultKafkaOutRequiredAcks)
	v.SetDefault("kafka.out.schema_registry_url", DefaultKafkaOutSchemaRegistryURL)
}

func setSummarizationDefaults(v *viper.Viper) {
	v.SetDefault("summarization.default.provider", string(DefaultSummarizerProvider))
	v.SetDefault("summarization.default.prompt", DefaultSummarizationPrompt)
	v.SetDefault("summarization.threshold", DefaultSummarizationThreshold)
	v.SetDefault("summarization.yandex.base_url", DefaultYandexBaseURL)
	v.SetDefault("summarization.yandex.temperature", DefaultYandexTemperature)
	v.SetDefault("summarization.gemini.base_url", DefaultGeminiBaseURL)
	v.SetDefault("summarization.gemini.model", DefaultGeminiModel)
	v.SetDefault("summarization.gemini.temperature", DefaultGeminiTemperature)
}

func setReliabilityDefaults(v *viper.Viper) {
	v.SetDefault("reliability.timeout_ms", DefaultReliabilityTimeoutMs)
	v.SetDefault("reliability.retry.attempts", DefaultReliabilityRetryAttempts)
	v.SetDefault("reliability.retry.delay_ms", DefaultReliabilityRetryDelayMs)
	v.SetDefault("reliability.retry.backoff", DefaultReliabilityRetryBackoff)
	v.SetDefault("reliability.retry.max_delay_ms", DefaultReliabilityRetryMaxDelayMs)
	v.SetDefault("reliability.retry.retryable_statuses", DefaultReliabilityRetryStatuses())
	v.SetDefault("reliability.circuit_breaker.enabled", DefaultReliabilityCBEnabled)
	v.SetDefault("reliability.circuit_breaker.name", DefaultReliabilityCBName)
	v.SetDefault("reliability.circuit_breaker.sliding_window_ms", DefaultReliabilityCBSlidingWindowMs)
	v.SetDefault("reliability.circuit_breaker.minimum_calls", DefaultReliabilityCBMinimumCalls)
	v.SetDefault("reliability.circuit_breaker.failure_rate_threshold", DefaultReliabilityCBFailureRate)
	v.SetDefault("reliability.circuit_breaker.open_state_timeout_ms", DefaultReliabilityCBOpenStateTimeoutMs)
	v.SetDefault("reliability.circuit_breaker.half_open_max_calls", DefaultReliabilityCBHalfOpenMaxCalls)
}

func setAIAgentEnvBindings(v *viper.Viper) {
	v.SetEnvPrefix("APP_AI_AGENT")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()

	for _, key := range aiAgentConfigKeys {
		_ = v.BindEnv(key)
	}
}

func readConfigFileIfExists(v *viper.Viper, pathEnvKey, defaultPath string) error {
	configPath := strings.TrimSpace(os.Getenv(pathEnvKey))
	if configPath == "" {
		configPath = defaultPath
	}

	configPath = filepath.Clean(configPath)
	if err := validateConfigPath(configPath); err != nil {
		return err
	}

	// #nosec G703 -- configPath is normalized and validated before filesystem access.
	if _, err := os.Stat(configPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}

		return fmt.Errorf("stat config file %q: %w", configPath, err)
	}

	v.SetConfigFile(configPath)

	if err := v.ReadInConfig(); err != nil {
		return fmt.Errorf("read config file %q: %w", configPath, err)
	}

	return nil
}

func validateConfigPath(configPath string) error {
	if configPath == "." || strings.Contains(configPath, "..") {
		return fmt.Errorf("config file path %q is not allowed", configPath)
	}

	return nil
}
