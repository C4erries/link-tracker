package config

import (
	"errors"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

type SummarizerProvider string

const (
	ProviderTruncate SummarizerProvider = "truncate"
	ProviderYandex   SummarizerProvider = "yandex"
	ProviderGemini   SummarizerProvider = "gemini"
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

	DefaultKafkaOutTopic             = "link.processed-updates.v2"
	DefaultKafkaOutClientID          = "ai-agent-processed-producer"
	DefaultKafkaOutDialTimeoutSec    = 5
	DefaultKafkaOutWriteTimeoutSec   = 5
	DefaultKafkaOutBatchTimeoutMs    = 100
	DefaultKafkaOutRequiredAcks      = "one"
	DefaultKafkaOutSchemaRegistryURL = "http://localhost:8085"

	DefaultFilteringMinLength = 20

	DefaultSummarizationThreshold = 200
	DefaultSummarizationPrompt    = "Summarize the following update in 2-3 sentences"
	DefaultSummarizerProvider     = ProviderTruncate
	DefaultYandexBaseURL          = "https://llm.api.cloud.yandex.net"
	DefaultYandexTemperature      = 0.3
	DefaultGeminiBaseURL          = "https://generativelanguage.googleapis.com"
	DefaultGeminiModel            = "gemini-2.5-flash-lite"
	DefaultGeminiTemperature      = 0.3

	DefaultGroupingWindowMs = 30000
	DefaultGroupingMaxSize  = 100

	DefaultCacheEnabled = true
	DefaultCacheTTLSec  = 86400

	DefaultReliabilityTimeoutMs            = 30_000
	DefaultReliabilityRetryAttempts        = uint(3)
	DefaultReliabilityRetryDelayMs         = uint(500)
	DefaultReliabilityRetryBackoff         = reliability.BackoffExponential
	DefaultReliabilityRetryMaxDelayMs      = 5_000
	DefaultReliabilityCBEnabled            = true
	DefaultReliabilityCBName               = "ai-agent-summarizer"
	DefaultReliabilityCBSlidingWindowMs    = uint(30_000)
	DefaultReliabilityCBMinimumCalls       = uint32(5)
	DefaultReliabilityCBFailureRate        = 0.7
	DefaultReliabilityCBOpenStateTimeoutMs = 15_000
	DefaultReliabilityCBHalfOpenMaxCalls   = uint32(2)

	DefaultConfigPath = "configs/ai-agent.yaml"
	ConfigPathEnvKey  = "APP_AI_AGENT_CONFIG_PATH"
)

type Config struct {
	Kafka          KafkaConfig          `mapstructure:"kafka"`
	Filtering      FilteringConfig      `mapstructure:"filtering"`
	Summarization  SummarizationConfig  `mapstructure:"summarization"`
	Prioritization PrioritizationConfig `mapstructure:"prioritization"`
	Grouping       GroupingConfig       `mapstructure:"grouping"`
	Cache          CacheConfig          `mapstructure:"cache"`
	Reliability    reliability.Config   `mapstructure:"reliability"`
}

type PrioritizationConfig struct {
	HighKeywords []string `mapstructure:"high-keywords"`
	LowKeywords  []string `mapstructure:"low-keywords"`
}

type GroupingConfig struct {
	WindowMs int `mapstructure:"window-ms"`
	MaxSize  int `mapstructure:"max-size"`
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
	Threshold int                               `mapstructure:"threshold"`
	Yandex    YandexConfig                      `mapstructure:"yandex"`
	Gemini    GeminiConfig                      `mapstructure:"gemini"`
	Default   SourceSummarizerConfig            `mapstructure:"default"`
	Sources   map[string]SourceSummarizerConfig `mapstructure:"sources"`
}

type SourceSummarizerConfig struct {
	Provider SummarizerProvider `mapstructure:"provider"`
	Prompt   string             `mapstructure:"prompt"`
}

type YandexConfig struct {
	BaseURL     string  `mapstructure:"base_url"`
	ModelURI    string  `mapstructure:"model_uri"`
	Token       string  `mapstructure:"token"`
	Temperature float64 `mapstructure:"temperature"`
}

type GeminiConfig struct {
	BaseURL     string  `mapstructure:"base_url"`
	Model       string  `mapstructure:"model"`
	Token       string  `mapstructure:"token"`
	Temperature float64 `mapstructure:"temperature"`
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

	normalizeSourceSummarizerConfig(&c.Summarization.Default)
	for k, entry := range c.Summarization.Sources {
		normalizeSourceSummarizerConfig(&entry)
		c.Summarization.Sources[k] = entry
	}
	c.Summarization.Yandex.BaseURL = strings.TrimSpace(c.Summarization.Yandex.BaseURL)
	c.Summarization.Yandex.ModelURI = strings.TrimSpace(c.Summarization.Yandex.ModelURI)
	c.Summarization.Yandex.Token = strings.TrimSpace(c.Summarization.Yandex.Token)
	c.Summarization.Gemini.BaseURL = strings.TrimSpace(c.Summarization.Gemini.BaseURL)
	c.Summarization.Gemini.Model = strings.TrimSpace(c.Summarization.Gemini.Model)
	c.Summarization.Gemini.Token = strings.TrimSpace(c.Summarization.Gemini.Token)

	c.Cache.Valkey.Password = strings.TrimSpace(c.Cache.Valkey.Password)
	c.Cache.Valkey.Addrs = normalizeStrings(c.Cache.Valkey.Addrs)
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

	allEntries := make([]SourceSummarizerConfig, 0, 1+len(c.Summarization.Sources))
	allEntries = append(allEntries, c.Summarization.Default)
	for _, e := range c.Summarization.Sources {
		allEntries = append(allEntries, e)
	}
	for _, entry := range allEntries {
		if err := validateSourceSummarizerConfig(entry, &c.Summarization); err != nil {
			return err
		}
	}

	if c.Grouping.WindowMs < 0 {
		return errors.New("grouping.window-ms must be >= 0 (0 means pass-through)")
	}

	if c.Grouping.MaxSize < 0 {
		return errors.New("grouping.max-size must be >= 0 (0 means no cap)")
	}

	if c.Cache.Enabled && c.Cache.Valkey.TTLSec <= 0 {
		return errors.New("cache.valkey.ttl_sec must be greater than zero when cache is enabled")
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

func normalizeSourceSummarizerConfig(e *SourceSummarizerConfig) {
	e.Provider = SummarizerProvider(strings.ToLower(strings.TrimSpace(string(e.Provider))))
	e.Prompt = strings.TrimSpace(e.Prompt)
}

func validateSourceSummarizerConfig(e SourceSummarizerConfig, cfg *SummarizationConfig) error {
	switch e.Provider {
	case ProviderTruncate:
		// no extra fields required
	case ProviderYandex:
		if cfg.Yandex.BaseURL == "" {
			return errors.New("summarization.yandex.base_url is required")
		}
		if cfg.Yandex.ModelURI == "" {
			return errors.New("summarization.yandex.model_uri is required")
		}
		if cfg.Yandex.Token == "" {
			return errors.New("summarization.yandex.token is required (set APP_AI_AGENT_SUMMARIZATION_YANDEX_TOKEN)")
		}
	case ProviderGemini:
		if cfg.Gemini.BaseURL == "" {
			return errors.New("summarization.gemini.base_url is required")
		}
		if cfg.Gemini.Model == "" {
			return errors.New("summarization.gemini.model is required")
		}
		if cfg.Gemini.Token == "" {
			return errors.New("summarization.gemini.token is required (set APP_AI_AGENT_SUMMARIZATION_GEMINI_TOKEN)")
		}
	default:
		return fmt.Errorf("summarization provider must be one of %q, %q, %q; got %q",
			ProviderTruncate, ProviderYandex, ProviderGemini, e.Provider)
	}
	return nil
}
