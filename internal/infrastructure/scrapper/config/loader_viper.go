package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

var scrapperConfigKeys = []string{
	"ai_agent.enabled",
	"ai_agent.brokers",
	"ai_agent.topic",
	"ai_agent.client_id",
	"ai_agent.dial_timeout_sec",
	"ai_agent.write_timeout_sec",
	"ai_agent.batch_timeout_ms",
	"ai_agent.required_acks",
	"ai_agent.schema_registry_url",
	"api.transport",
	"http.addr",
	"grpc.addr",
	"bot.notifications.transport",
	"bot.notifications.timeout_sec",
	"bot.notifications.http.base_url",
	"bot.notifications.http.fallback.kafka_enabled",
	"bot.notifications.grpc.target",
	"bot.notifications.kafka.brokers",
	"bot.notifications.kafka.event_topics",
	"bot.notifications.kafka.client_id",
	"bot.notifications.kafka.dial_timeout_sec",
	"bot.notifications.kafka.write_timeout_sec",
	"bot.notifications.kafka.batch_timeout_ms",
	"bot.notifications.kafka.required_acks",
	"bot.notifications.kafka.schema_registry_url",
	"metadata.timeout_sec",
	"metadata.github.base_url",
	"metadata.github.token",
	"metadata.stackoverflow.base_url",
	"scheduler.check_interval_sec",
	"scheduler.batch_size",
	"scheduler.workers",
	"scheduler.outbox.poll_interval_ms",
	"scheduler.outbox.batch_size",
	"scheduler.outbox.publish_batch_size",
	"scheduler.outbox.workers",
	"scheduler.outbox.reserve_ttl_sec",
	"scheduler.outbox.max_attempts",
	"scheduler.outbox.initial_backoff_ms",
	"scheduler.outbox.max_backoff_ms",
	"db.access_type",
	"db.postgres.host",
	"db.postgres.port",
	"db.postgres.database",
	"db.postgres.user",
	"db.postgres.password",
	"db.postgres.ssl_mode",
	"cache.enabled",
	"cache.valkey.addrs",
	"cache.valkey.password",
	"cache.valkey.ttl_sec",
	"cache.valkey.client_side.enabled",
	"cache.valkey.client_side.ttl_sec",
	"http.rate_limit.enabled",
	"http.rate_limit.rps",
	"http.rate_limit.burst",
	"http.rate_limit.per_ip_ttl_sec",
	"http.rate_limit.trust_forwarded_for",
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

	setScrapperDefaults(v)
	setScrapperEnvBindings(v)

	if err := readConfigFileIfExists(v, ConfigPathEnvKey, DefaultConfigPath); err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal scrapper config: %w", err)
	}

	return cfg, nil
}

func setScrapperDefaults(v *viper.Viper) {
	setAIAgentDefaults(v)
	v.SetDefault("api.transport", DefaultAPITransport)
	v.SetDefault("http.addr", DefaultHTTPAddr)
	v.SetDefault("grpc.addr", DefaultGRPCAddr)
	v.SetDefault("bot.notifications.transport", DefaultBotNotificationsTransport)
	v.SetDefault("bot.notifications.timeout_sec", DefaultBotTimeoutSec)
	v.SetDefault("bot.notifications.http.base_url", DefaultBotBaseURL)
	v.SetDefault("bot.notifications.grpc.target", DefaultBotNotificationsGRPCTarget)
	v.SetDefault("bot.notifications.kafka.event_topics", map[string]string{
		contracts.LinkUpdateEventType.String(): DefaultBotKafkaTopic,
	})
	v.SetDefault("bot.notifications.kafka.client_id", DefaultBotKafkaClientID)
	v.SetDefault("bot.notifications.kafka.dial_timeout_sec", DefaultBotKafkaDialTimeoutSec)
	v.SetDefault("bot.notifications.kafka.write_timeout_sec", DefaultBotKafkaWriteTimeoutSec)
	v.SetDefault("bot.notifications.kafka.batch_timeout_ms", DefaultBotKafkaBatchTimeoutMs)
	v.SetDefault("bot.notifications.kafka.required_acks", DefaultBotKafkaRequiredAcks)
	v.SetDefault("bot.notifications.kafka.schema_registry_url", DefaultBotKafkaSchemaRegistryURL)
	v.SetDefault("metadata.timeout_sec", DefaultMetadataTimeoutSec)
	v.SetDefault("scheduler.check_interval_sec", DefaultCheckIntervalSec)
	v.SetDefault("scheduler.batch_size", DefaultBatchSize)
	v.SetDefault("scheduler.workers", DefaultWorkers)
	v.SetDefault("scheduler.outbox.poll_interval_ms", DefaultOutboxPollIntervalMs)
	v.SetDefault("scheduler.outbox.batch_size", DefaultOutboxBatchSize)
	v.SetDefault("scheduler.outbox.publish_batch_size", DefaultOutboxPublishBatchSize)
	v.SetDefault("scheduler.outbox.workers", DefaultOutboxWorkers)
	v.SetDefault("scheduler.outbox.reserve_ttl_sec", DefaultOutboxReserveTTLSec)
	v.SetDefault("scheduler.outbox.max_attempts", DefaultOutboxMaxAttempts)
	v.SetDefault("scheduler.outbox.initial_backoff_ms", DefaultOutboxInitialBackoffMs)
	v.SetDefault("scheduler.outbox.max_backoff_ms", DefaultOutboxMaxBackoffMs)
	v.SetDefault("db.access_type", DefaultDBAccessType)
	v.SetDefault("db.postgres.port", DefaultPostgresPort)
	v.SetDefault("db.postgres.ssl_mode", DefaultPostgresSSLMode)
	v.SetDefault("cache.enabled", DefaultCacheEnabled)
	v.SetDefault("cache.valkey.client_side.enabled", DefaultClientSideCacheEnabled)
	setReliabilityDefaults(v)
	setRateLimitDefaults(v)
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

func setAIAgentDefaults(v *viper.Viper) {
	v.SetDefault("ai_agent.enabled", DefaultAIAgentEnabled)
	v.SetDefault("ai_agent.topic", DefaultAIAgentTopic)
	v.SetDefault("ai_agent.client_id", DefaultAIAgentClientID)
	v.SetDefault("ai_agent.dial_timeout_sec", DefaultAIAgentDialTimeoutSec)
	v.SetDefault("ai_agent.write_timeout_sec", DefaultAIAgentWriteTimeoutSec)
	v.SetDefault("ai_agent.batch_timeout_ms", DefaultAIAgentBatchTimeoutMs)
	v.SetDefault("ai_agent.required_acks", DefaultAIAgentRequiredAcks)
	v.SetDefault("ai_agent.schema_registry_url", DefaultAIAgentSchemaRegistryURL)
}

func setRateLimitDefaults(v *viper.Viper) {
	v.SetDefault("http.rate_limit.enabled", DefaultRateLimitEnabled)
	v.SetDefault("http.rate_limit.rps", DefaultRateLimitRPS)
	v.SetDefault("http.rate_limit.burst", DefaultRateLimitBurst)
	v.SetDefault("http.rate_limit.max_ips", DefaultRateLimitMaxIPs)
	v.SetDefault("http.rate_limit.trust_forwarded_for", DefaultRateLimitTrustForwardedFor)
}

func setScrapperEnvBindings(v *viper.Viper) {
	v.SetEnvPrefix("APP_SCRAPPER")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	for _, key := range scrapperConfigKeys {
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
