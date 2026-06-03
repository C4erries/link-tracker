package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

var botConfigKeys = []string{
	"telegram.enabled",
	"telegram.token",
	"telegram.poll_timeout_sec",
	"http.addr",
	"grpc.addr",
	"scrapper.transport",
	"scrapper.timeout_sec",
	"scrapper.http.base_url",
	"scrapper.grpc.target",
	"storage.session.ttl",
	"storage.session.max_size",
	"notifications.transport",
	"notifications.kafka.brokers",
	"notifications.kafka.topic",
	"notifications.kafka.group_id",
	"notifications.kafka.client_id",
	"notifications.kafka.dial_timeout_sec",
	"notifications.kafka.max_wait_ms",
	"notifications.kafka.commit_interval_ms",
	"notifications.kafka.retry_attempts",
	"notifications.kafka.initial_backoff_ms",
	"notifications.kafka.max_backoff_ms",
	"notifications.kafka.dlq_topic",
	"notifications.kafka.schema_registry_url",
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
	"metrics.addr",
}

func loadWithViper() (Config, error) {
	v := viper.New()

	setBotDefaults(v)
	setBotEnvBindings(v)

	if err := readConfigFileIfExists(v, ConfigPathEnvKey, DefaultConfigPath); err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal bot config: %w", err)
	}

	return cfg, nil
}

func setBotDefaults(v *viper.Viper) {
	v.SetDefault("telegram.enabled", DefaultTelegramEnabled)
	v.SetDefault("telegram.poll_timeout_sec", DefaultPollTimeoutSec)
	v.SetDefault("http.addr", DefaultHTTPAddr)
	v.SetDefault("grpc.addr", DefaultGRPCAddr)
	v.SetDefault("scrapper.transport", DefaultScrapperTransport)
	v.SetDefault("scrapper.timeout_sec", DefaultScrapperTimeoutSec)
	v.SetDefault("scrapper.http.base_url", DefaultScrapperBaseURL)
	v.SetDefault("scrapper.grpc.target", DefaultScrapperGRPCTarget)
	v.SetDefault("storage.session.ttl", DefaultSessionTTL)
	v.SetDefault("storage.session.max_size", DefaultSessionMaxSize)
	v.SetDefault("notifications.transport", DefaultNotificationsTransport)
	v.SetDefault("notifications.kafka.topic", DefaultNotificationsKafkaTopic)
	v.SetDefault("notifications.kafka.group_id", DefaultNotificationsKafkaGroupID)
	v.SetDefault("notifications.kafka.client_id", DefaultNotificationsKafkaClientID)
	v.SetDefault("notifications.kafka.dial_timeout_sec", DefaultNotificationsKafkaDialTimeoutSec)
	v.SetDefault("notifications.kafka.max_wait_ms", DefaultNotificationsKafkaMaxWaitMs)
	v.SetDefault("notifications.kafka.commit_interval_ms", DefaultNotificationsKafkaCommitIntervalMs)
	v.SetDefault("notifications.kafka.retry_attempts", DefaultNotificationsKafkaRetryAttempts)
	v.SetDefault("notifications.kafka.initial_backoff_ms", DefaultNotificationsKafkaInitialBackoffMs)
	v.SetDefault("notifications.kafka.max_backoff_ms", DefaultNotificationsKafkaMaxBackoffMs)
	v.SetDefault("notifications.kafka.dlq_topic", DefaultNotificationsKafkaDLQTopic)
	v.SetDefault("notifications.kafka.schema_registry_url", DefaultNotificationsKafkaSchemaRegistryURL)
	setReliabilityDefaults(v)
	setRateLimitDefaults(v)
	v.SetDefault("metrics.addr", DefaultMetricsAddr)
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

func setRateLimitDefaults(v *viper.Viper) {
	v.SetDefault("http.rate_limit.enabled", DefaultRateLimitEnabled)
	v.SetDefault("http.rate_limit.rps", DefaultRateLimitRPS)
	v.SetDefault("http.rate_limit.burst", DefaultRateLimitBurst)
	v.SetDefault("http.rate_limit.max_ips", DefaultRateLimitMaxIPs)
	v.SetDefault("http.rate_limit.trust_forwarded_for", DefaultRateLimitTrustForwardedFor)
}

func setBotEnvBindings(v *viper.Viper) {
	v.SetEnvPrefix("APP_BOT")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	for _, key := range botConfigKeys {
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
