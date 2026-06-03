package config

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

const (
	DefaultMetricsAddr = ":8011"

	DefaultPollTimeoutSec                      = 60
	DefaultTelegramEnabled                     = true
	DefaultScrapperBaseURL                     = "http://localhost:8081"
	DefaultScrapperTimeoutSec                  = 10
	DefaultHTTPAddr                            = ":8080"
	DefaultGRPCAddr                            = ":8090"
	DefaultScrapperTransport                   = TransportHTTP
	DefaultScrapperGRPCTarget                  = "localhost:8091"
	DefaultNotificationsTransport              = TransportKafka
	DefaultNotificationsKafkaTopic             = "link.processed-updates.v2"
	DefaultNotificationsKafkaGroupID           = "bot-processed-updates-v2-consumer-group"
	DefaultNotificationsKafkaClientID          = "bot-processed-updates-v2-consumer"
	DefaultNotificationsKafkaDialTimeoutSec    = 5
	DefaultNotificationsKafkaMaxWaitMs         = 500
	DefaultNotificationsKafkaCommitIntervalMs  = 1000
	DefaultNotificationsKafkaRetryAttempts     = 3
	DefaultNotificationsKafkaInitialBackoffMs  = 200
	DefaultNotificationsKafkaMaxBackoffMs      = 2000
	DefaultNotificationsKafkaDLQTopic          = "link.processed-updates.v2.dlq"
	DefaultNotificationsKafkaSchemaRegistryURL = "http://localhost:8085"

	DefaultSessionTTL     = 30 * time.Minute
	DefaultSessionMaxSize = 10_000

	DefaultConfigPath = "configs/bot.yaml"
	ConfigPathEnvKey  = "APP_BOT_CONFIG_PATH"
)

const (
	TransportHTTP  = "http"
	TransportGRPC  = "grpc"
	TransportKafka = "kafka"
)

type Config struct {
	Telegram      TelegramConfig      `mapstructure:"telegram"`
	HTTP          HTTPConfig          `mapstructure:"http"`
	GRPC          GRPCConfig          `mapstructure:"grpc"`
	Scrapper      ScrapperConfig      `mapstructure:"scrapper"`
	Storage       StorageConfig       `mapstructure:"storage"`
	Notifications NotificationsConfig `mapstructure:"notifications"`
	Reliability   reliability.Config  `mapstructure:"reliability"`
	Metrics       MetricsConfig       `mapstructure:"metrics"`
}

type MetricsConfig struct {
	Addr string `mapstructure:"addr"`
}

type StorageConfig struct {
	Session SessionStorageConfig `mapstructure:"session"`
}

type SessionStorageConfig struct {
	TTL     time.Duration `mapstructure:"ttl"`
	MaxSize int           `mapstructure:"max_size"`
}

type TelegramConfig struct {
	Enabled        bool   `mapstructure:"enabled"`
	Token          string `mapstructure:"token"`
	PollTimeoutSec int    `mapstructure:"poll_timeout_sec"`
}

type HTTPConfig struct {
	Addr      string          `mapstructure:"addr"`
	RateLimit RateLimitConfig `mapstructure:"rate_limit"`
}

type GRPCConfig struct {
	Addr string `mapstructure:"addr"`
}

type ScrapperConfig struct {
	Transport  string             `mapstructure:"transport"`
	TimeoutSec int                `mapstructure:"timeout_sec"`
	HTTP       ScrapperHTTPConfig `mapstructure:"http"`
	GRPC       ScrapperGRPCConfig `mapstructure:"grpc"`
}

type ScrapperHTTPConfig struct {
	BaseURL string `mapstructure:"base_url"`
}

type ScrapperGRPCConfig struct {
	Target string `mapstructure:"target"`
}

type NotificationsConfig struct {
	Transport string                   `mapstructure:"transport"`
	Kafka     NotificationsKafkaConfig `mapstructure:"kafka"`
}

type NotificationsKafkaConfig struct {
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

func LoadFromEnv() (Config, error) {
	return Load()
}

func (c *Config) normalize() {
	c.Telegram.Token = strings.TrimSpace(c.Telegram.Token)
	c.HTTP.Addr = strings.TrimSpace(c.HTTP.Addr)
	c.GRPC.Addr = strings.TrimSpace(c.GRPC.Addr)
	c.Scrapper.Transport = strings.ToLower(strings.TrimSpace(c.Scrapper.Transport))
	c.Scrapper.HTTP.BaseURL = strings.TrimSpace(c.Scrapper.HTTP.BaseURL)
	c.Scrapper.GRPC.Target = strings.TrimSpace(c.Scrapper.GRPC.Target)
	c.Notifications.Transport = strings.ToLower(strings.TrimSpace(c.Notifications.Transport))
	c.Notifications.Kafka.Topic = strings.TrimSpace(c.Notifications.Kafka.Topic)
	c.Notifications.Kafka.GroupID = strings.TrimSpace(c.Notifications.Kafka.GroupID)
	c.Notifications.Kafka.ClientID = strings.TrimSpace(c.Notifications.Kafka.ClientID)
	c.Notifications.Kafka.Brokers = normalizeStrings(c.Notifications.Kafka.Brokers)
	c.Notifications.Kafka.DLQTopic = strings.TrimSpace(c.Notifications.Kafka.DLQTopic)
	c.Notifications.Kafka.SchemaRegistryURL = strings.TrimSpace(c.Notifications.Kafka.SchemaRegistryURL)
}

func (c *Config) validate() error {
	if c.Telegram.Enabled && c.Telegram.Token == "" {
		return errors.New("app_bot_telegram_token is required")
	}

	if c.Telegram.PollTimeoutSec <= 0 {
		return errors.New("telegram.poll_timeout_sec must be greater than zero")
	}

	if c.Scrapper.TimeoutSec <= 0 {
		return errors.New("scrapper.timeout_sec must be greater than zero")
	}

	if c.Storage.Session.TTL < 0 {
		return errors.New("storage.session.ttl must be non-negative")
	}

	if c.Storage.Session.MaxSize < 0 {
		return errors.New("storage.session.max_size must be non-negative")
	}

	if err := c.validateScrapperGateway(); err != nil {
		return err
	}

	if err := c.validateNotifications(); err != nil {
		return err
	}

	if err := c.Reliability.Validate(); err != nil {
		return fmt.Errorf("reliability: %w", err)
	}

	if err := c.HTTP.RateLimit.Validate(); err != nil {
		return err
	}

	return nil
}

func (c *Config) validateScrapperGateway() error {
	switch c.Scrapper.Transport {
	case TransportHTTP:
		if c.Scrapper.HTTP.BaseURL == "" {
			return errors.New("scrapper.http.base_url is required")
		}
	case TransportGRPC:
		if c.Scrapper.GRPC.Target == "" {
			return errors.New("scrapper.grpc.target is required")
		}
	default:
		return fmt.Errorf("scrapper.transport must be either %q or %q", TransportHTTP, TransportGRPC)
	}

	return nil
}

func (c *Config) validateNotifications() error {
	switch c.Notifications.Transport {
	case TransportHTTP:
		if c.HTTP.Addr == "" {
			return errors.New("http.addr is required")
		}
	case TransportGRPC:
		if c.GRPC.Addr == "" {
			return errors.New("grpc.addr is required")
		}
	case TransportKafka:
		if err := validateKafkaNotifications(&c.Notifications.Kafka); err != nil {
			return err
		}
	default:
		return fmt.Errorf(
			"notifications.transport must be either %q, %q or %q",
			TransportHTTP,
			TransportGRPC,
			TransportKafka,
		)
	}

	return nil
}

func validateKafkaNotifications(cfg *NotificationsKafkaConfig) error {
	if len(cfg.Brokers) == 0 {
		return errors.New("notifications.kafka.brokers is required")
	}

	if cfg.Topic == "" {
		return errors.New("notifications.kafka.topic is required")
	}

	if cfg.GroupID == "" {
		return errors.New("notifications.kafka.group_id is required")
	}

	if cfg.ClientID == "" {
		return errors.New("notifications.kafka.client_id is required")
	}

	if cfg.DialTimeoutSec <= 0 {
		return errors.New("notifications.kafka.dial_timeout_sec must be greater than zero")
	}

	if cfg.MaxWaitMs <= 0 {
		return errors.New("notifications.kafka.max_wait_ms must be greater than zero")
	}

	if cfg.CommitIntervalMs <= 0 {
		return errors.New("notifications.kafka.commit_interval_ms must be greater than zero")
	}

	if cfg.RetryAttempts < 0 {
		return errors.New("notifications.kafka.retry_attempts must be greater than or equal to zero")
	}

	if cfg.InitialBackoffMs <= 0 {
		return errors.New("notifications.kafka.initial_backoff_ms must be greater than zero")
	}

	if cfg.MaxBackoffMs <= 0 {
		return errors.New("notifications.kafka.max_backoff_ms must be greater than zero")
	}

	if cfg.MaxBackoffMs < cfg.InitialBackoffMs {
		return errors.New("notifications.kafka.max_backoff_ms must be greater than or equal to initial_backoff_ms")
	}

	if cfg.DLQTopic == "" {
		return errors.New("notifications.kafka.dlq_topic is required")
	}

	if cfg.SchemaRegistryURL == "" {
		return errors.New("notifications.kafka.schema_registry_url is required")
	}

	return nil
}

func normalizeStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	normalized := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}

		normalized = append(normalized, trimmed)
	}

	return normalized
}
