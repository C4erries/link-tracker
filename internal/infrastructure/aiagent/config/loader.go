package config

import (
	"errors"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

const (
	DefaultKafkaInTopic             = "link.raw-updates"
	DefaultKafkaInGroupID           = "ai-agent-consumer-group"
	DefaultKafkaInClientID          = "ai-agent-consumer"
	DefaultKafkaInDialTimeoutSec    = 5
	DefaultKafkaInMaxWaitMs         = 500
	DefaultKafkaInCommitIntervalMs  = 1000
	DefaultKafkaInRetryAttempts     = 3
	DefaultKafkaInInitialBackoffMs  = 200
	DefaultKafkaInMaxBackoffMs      = 2000
	DefaultKafkaInDLQTopic          = "link.raw-updates.dlq"
	DefaultKafkaInSchemaRegistryURL = "http://localhost:8085"

	DefaultKafkaOutTopic             = "link.processed-updates"
	DefaultKafkaOutClientID          = "ai-agent-processed-producer"
	DefaultKafkaOutDialTimeoutSec    = 5
	DefaultKafkaOutWriteTimeoutSec   = 5
	DefaultKafkaOutBatchTimeoutMs    = 100
	DefaultKafkaOutRequiredAcks      = "one"
	DefaultKafkaOutSchemaRegistryURL = "http://localhost:8085"

	DefaultFilteringMinLength = 20

	DefaultSummarizationThreshold = 500
	DefaultSummarizationPrompt    = "Summarize the following update in 2-3 sentences"
	DefaultHuggingFaceBaseURL     = "https://api-inference.huggingface.co"
	DefaultHuggingFaceModel       = "facebook/bart-large-cnn"

	DefaultCacheEnabled = true
	DefaultCacheTTLSec  = 86400

	DefaultReliabilityTimeoutMs            = 30_000
	DefaultReliabilityRetryAttempts        = uint(3)
	DefaultReliabilityRetryDelayMs         = uint(500)
	DefaultReliabilityRetryBackoff         = reliability.BackoffExponential
	DefaultReliabilityRetryMaxDelayMs      = 5_000
	DefaultReliabilityCBEnabled            = true
	DefaultReliabilityCBName               = "ai-agent-huggingface"
	DefaultReliabilityCBSlidingWindowMs    = uint(30_000)
	DefaultReliabilityCBMinimumCalls       = uint32(5)
	DefaultReliabilityCBFailureRate        = 0.7
	DefaultReliabilityCBOpenStateTimeoutMs = 15_000
	DefaultReliabilityCBHalfOpenMaxCalls   = uint32(2)

	DefaultTelemetryServiceName = "ai-agent"

	DefaultConfigPath = "configs/ai-agent.yaml"
	ConfigPathEnvKey  = "APP_AI_AGENT_CONFIG_PATH"
)

type Config struct {
	Kafka         KafkaConfig         `mapstructure:"kafka"`
	Filtering     FilteringConfig     `mapstructure:"filtering"`
	Summarization SummarizationConfig `mapstructure:"summarization"`
	Cache         CacheConfig         `mapstructure:"cache"`
	Reliability   reliability.Config  `mapstructure:"reliability"`
	Telemetry     TelemetryConfig     `mapstructure:"telemetry"`
}

type KafkaConfig struct {
	In  KafkaInConfig  `mapstructure:"in"`
	Out KafkaOutConfig `mapstructure:"out"`
}

type KafkaInConfig struct {
	Brokers           []string `mapstructure:"brokers"`
	Topic             string   `mapstructure:"topic"`
	GroupID           string   `mapstructure:"group_id"`
	ClientID          string   `mapstructure:"client_id"`
	DialTimeoutSec    int      `mapstructure:"dial_timeout_sec"`
	MaxWaitMs         int      `mapstructure:"max_wait_ms"`
	CommitIntervalMs  int      `mapstructure:"commit_interval_ms"`
	RetryAttempts     int      `mapstructure:"retry_attempts"`
	InitialBackoffMs  int      `mapstructure:"initial_backoff_ms"`
	MaxBackoffMs      int      `mapstructure:"max_backoff_ms"`
	DLQTopic          string   `mapstructure:"dlq_topic"`
	SchemaRegistryURL string   `mapstructure:"schema_registry_url"`
}

type KafkaOutConfig struct {
	Brokers           []string `mapstructure:"brokers"`
	Topic             string   `mapstructure:"topic"`
	ClientID          string   `mapstructure:"client_id"`
	DialTimeoutSec    int      `mapstructure:"dial_timeout_sec"`
	WriteTimeoutSec   int      `mapstructure:"write_timeout_sec"`
	BatchTimeoutMs    int      `mapstructure:"batch_timeout_ms"`
	RequiredAcks      string   `mapstructure:"required_acks"`
	SchemaRegistryURL string   `mapstructure:"schema_registry_url"`
}

type FilteringConfig struct {
	StopWords       []string `mapstructure:"stop_words"`
	ExcludedAuthors []string `mapstructure:"excluded_authors"`
	MinLength       int      `mapstructure:"min_length"`
}

type SummarizationConfig struct {
	Threshold   int               `mapstructure:"threshold"`
	Prompt      string            `mapstructure:"prompt"`
	HuggingFace HuggingFaceConfig `mapstructure:"huggingface"`
}

type HuggingFaceConfig struct {
	BaseURL string `mapstructure:"base_url"`
	Model   string `mapstructure:"model"`
	Token   string `mapstructure:"token"`
}

type CacheConfig struct {
	Enabled bool         `mapstructure:"enabled"`
	Valkey  ValkeyConfig `mapstructure:"valkey"`
}

type ValkeyConfig struct {
	Addrs    []string `mapstructure:"addrs"`
	Password string   `mapstructure:"password"`
	TTLSec   int      `mapstructure:"ttl_sec"`
}

type TelemetryConfig struct {
	ServiceName  string `mapstructure:"service_name"`
	OTLPEndpoint string `mapstructure:"otlp_endpoint"`
}

func Load() (Config, error) {
	cfg, err := loadWithViper()
	if err != nil {
		return Config{}, err
	}

	cfg.normalize()

	if err = cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c *Config) normalize() {
	c.Kafka.In.Topic = strings.TrimSpace(c.Kafka.In.Topic)
	c.Kafka.In.GroupID = strings.TrimSpace(c.Kafka.In.GroupID)
	c.Kafka.In.ClientID = strings.TrimSpace(c.Kafka.In.ClientID)
	c.Kafka.In.DLQTopic = strings.TrimSpace(c.Kafka.In.DLQTopic)
	c.Kafka.In.SchemaRegistryURL = strings.TrimSpace(c.Kafka.In.SchemaRegistryURL)
	c.Kafka.In.Brokers = normalizeStrings(c.Kafka.In.Brokers)

	c.Kafka.Out.Topic = strings.TrimSpace(c.Kafka.Out.Topic)
	c.Kafka.Out.ClientID = strings.TrimSpace(c.Kafka.Out.ClientID)
	c.Kafka.Out.RequiredAcks = strings.ToLower(strings.TrimSpace(c.Kafka.Out.RequiredAcks))
	c.Kafka.Out.SchemaRegistryURL = strings.TrimSpace(c.Kafka.Out.SchemaRegistryURL)
	c.Kafka.Out.Brokers = normalizeStrings(c.Kafka.Out.Brokers)

	c.Summarization.Prompt = strings.TrimSpace(c.Summarization.Prompt)
	c.Summarization.HuggingFace.BaseURL = strings.TrimSpace(c.Summarization.HuggingFace.BaseURL)
	c.Summarization.HuggingFace.Model = strings.TrimSpace(c.Summarization.HuggingFace.Model)
	c.Summarization.HuggingFace.Token = strings.TrimSpace(c.Summarization.HuggingFace.Token)

	c.Cache.Valkey.Password = strings.TrimSpace(c.Cache.Valkey.Password)
	c.Cache.Valkey.Addrs = normalizeStrings(c.Cache.Valkey.Addrs)

	c.Telemetry.ServiceName = strings.TrimSpace(c.Telemetry.ServiceName)
	c.Telemetry.OTLPEndpoint = strings.TrimSpace(c.Telemetry.OTLPEndpoint)
}

func (c *Config) validate() error {
	if err := validateKafkaIn(&c.Kafka.In); err != nil {
		return err
	}

	if err := validateKafkaOut(&c.Kafka.Out); err != nil {
		return err
	}

	if c.Summarization.Threshold <= 0 {
		return errors.New("summarization.threshold must be greater than zero")
	}

	if c.Summarization.HuggingFace.BaseURL == "" {
		return errors.New("summarization.huggingface.base_url is required")
	}

	if c.Summarization.HuggingFace.Model == "" {
		return errors.New("summarization.huggingface.model is required")
	}

	if c.Summarization.HuggingFace.Token == "" {
		return errors.New("summarization.huggingface.token is required (set APP_AI_AGENT_SUMMARIZATION_HUGGINGFACE_TOKEN)")
	}

	if c.Cache.Enabled && c.Cache.Valkey.TTLSec <= 0 {
		return errors.New("cache.valkey.ttl_sec must be greater than zero when cache is enabled")
	}

	if c.Telemetry.ServiceName == "" {
		return errors.New("telemetry.service_name is required")
	}

	if err := c.Reliability.Validate(); err != nil {
		return fmt.Errorf("reliability: %w", err)
	}

	return nil
}

func validateKafkaIn(cfg *KafkaInConfig) error {
	if len(cfg.Brokers) == 0 {
		return errors.New("kafka.in.brokers is required")
	}

	if cfg.Topic == "" {
		return errors.New("kafka.in.topic is required")
	}

	if cfg.GroupID == "" {
		return errors.New("kafka.in.group_id is required")
	}

	if cfg.ClientID == "" {
		return errors.New("kafka.in.client_id is required")
	}

	if cfg.DialTimeoutSec <= 0 {
		return errors.New("kafka.in.dial_timeout_sec must be greater than zero")
	}

	if cfg.MaxWaitMs <= 0 {
		return errors.New("kafka.in.max_wait_ms must be greater than zero")
	}

	if cfg.CommitIntervalMs <= 0 {
		return errors.New("kafka.in.commit_interval_ms must be greater than zero")
	}

	if cfg.RetryAttempts < 0 {
		return errors.New("kafka.in.retry_attempts must be greater than or equal to zero")
	}

	if cfg.InitialBackoffMs <= 0 {
		return errors.New("kafka.in.initial_backoff_ms must be greater than zero")
	}

	if cfg.MaxBackoffMs <= 0 {
		return errors.New("kafka.in.max_backoff_ms must be greater than zero")
	}

	if cfg.MaxBackoffMs < cfg.InitialBackoffMs {
		return errors.New("kafka.in.max_backoff_ms must be greater than or equal to initial_backoff_ms")
	}

	if cfg.DLQTopic == "" {
		return errors.New("kafka.in.dlq_topic is required")
	}

	if cfg.SchemaRegistryURL == "" {
		return errors.New("kafka.in.schema_registry_url is required")
	}

	return nil
}

func validateKafkaOut(cfg *KafkaOutConfig) error {
	if len(cfg.Brokers) == 0 {
		return errors.New("kafka.out.brokers is required")
	}

	if cfg.Topic == "" {
		return errors.New("kafka.out.topic is required")
	}

	if cfg.ClientID == "" {
		return errors.New("kafka.out.client_id is required")
	}

	if cfg.DialTimeoutSec <= 0 {
		return errors.New("kafka.out.dial_timeout_sec must be greater than zero")
	}

	if cfg.WriteTimeoutSec <= 0 {
		return errors.New("kafka.out.write_timeout_sec must be greater than zero")
	}

	if cfg.BatchTimeoutMs <= 0 {
		return errors.New("kafka.out.batch_timeout_ms must be greater than zero")
	}

	switch cfg.RequiredAcks {
	case "none", "one", "all":
	default:
		return fmt.Errorf("kafka.out.required_acks must be one of \"none\", \"one\", \"all\"; got %q", cfg.RequiredAcks)
	}

	if cfg.SchemaRegistryURL == "" {
		return errors.New("kafka.out.schema_registry_url is required")
	}

	return nil
}

func normalizeStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	normalized := make([]string, 0, len(values))
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			continue
		}

		normalized = append(normalized, trimmed)
	}

	return normalized
}

func DefaultReliabilityRetryStatuses() []int {
	return []int{429, 502, 503, 504}
}
