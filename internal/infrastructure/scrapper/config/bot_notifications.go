package config

import (
	"errors"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

const (
	DefaultBotBaseURL                 = "http://localhost:8080"
	DefaultBotNotificationsGRPCTarget = "localhost:8090"
	DefaultBotNotificationsTransport  = TransportKafka
	DefaultBotTimeoutSec              = 5
	DefaultBotKafkaTopic              = "link.updates"
	DefaultBotKafkaClientID           = "scrapper-link-updates-producer"
	DefaultBotKafkaDialTimeoutSec     = 5
	DefaultBotKafkaWriteTimeoutSec    = 5
	DefaultBotKafkaBatchTimeoutMs     = 100
	DefaultBotKafkaRequiredAcks       = KafkaRequiredAcksOne
	DefaultBotKafkaSchemaRegistryURL  = "http://localhost:8085"
)

const (
	KafkaRequiredAcksOne = "one"
	KafkaRequiredAcksAll = "all"
)

type BotConfig struct {
	Notifications BotNotificationsConfig `mapstructure:"notifications"`
}

type BotNotificationsConfig struct {
	Transport  string         `mapstructure:"transport"`
	TimeoutSec int            `mapstructure:"timeout_sec"`
	HTTP       BotHTTPConfig  `mapstructure:"http"`
	GRPC       BotGRPCConfig  `mapstructure:"grpc"`
	Kafka      BotKafkaConfig `mapstructure:"kafka"`
}

type BotHTTPConfig struct {
	BaseURL  string                `mapstructure:"base_url"`
	Fallback BotHTTPFallbackConfig `mapstructure:"fallback"`
}

type BotHTTPFallbackConfig struct {
	KafkaEnabled bool `mapstructure:"kafka_enabled"`
}

type BotGRPCConfig struct {
	Target string `mapstructure:"target"`
}

type BotKafkaConfig struct {
	Brokers           []string          `mapstructure:"brokers"`
	EventTopics       map[string]string `mapstructure:"event_topics"`
	ClientID          string            `mapstructure:"client_id"`
	DialTimeoutSec    int               `mapstructure:"dial_timeout_sec"`
	WriteTimeoutSec   int               `mapstructure:"write_timeout_sec"`
	BatchTimeoutMs    int               `mapstructure:"batch_timeout_ms"`
	RequiredAcks      string            `mapstructure:"required_acks"`
	SchemaRegistryURL string            `mapstructure:"schema_registry_url"`
}

func (c *BotConfig) normalize() {
	c.Notifications.Transport = strings.ToLower(strings.TrimSpace(c.Notifications.Transport))
	c.Notifications.HTTP.BaseURL = strings.TrimSpace(c.Notifications.HTTP.BaseURL)
	c.Notifications.GRPC.Target = strings.TrimSpace(c.Notifications.GRPC.Target)
	c.Notifications.Kafka.EventTopics = normalizeStringMap(c.Notifications.Kafka.EventTopics)
	c.Notifications.Kafka.ClientID = strings.TrimSpace(c.Notifications.Kafka.ClientID)
	c.Notifications.Kafka.RequiredAcks = strings.ToLower(strings.TrimSpace(c.Notifications.Kafka.RequiredAcks))
	c.Notifications.Kafka.SchemaRegistryURL = strings.TrimSpace(c.Notifications.Kafka.SchemaRegistryURL)
	c.Notifications.Kafka.Brokers = normalizeStrings(c.Notifications.Kafka.Brokers)
}

func (c *Config) validateBotNotifications() error {
	switch c.Bot.Notifications.Transport {
	case TransportHTTP:
		if c.Bot.Notifications.HTTP.BaseURL == "" {
			return errors.New("bot.notifications.http.base_url is required")
		}
		if c.Bot.Notifications.HTTP.Fallback.KafkaEnabled {
			if err := c.Bot.Notifications.Kafka.validate(); err != nil {
				return fmt.Errorf("bot.notifications.http.fallback.kafka_enabled requires kafka config: %w", err)
			}
		}
	case TransportGRPC:
		if c.Bot.Notifications.GRPC.Target == "" {
			return errors.New("bot.notifications.grpc.target is required")
		}
	case TransportKafka, TransportOutbox:
		if err := c.Bot.Notifications.Kafka.validate(); err != nil {
			return err
		}
	default:
		return fmt.Errorf(
			"bot.notifications.transport must be either %q, %q, %q or %q",
			TransportHTTP,
			TransportGRPC,
			TransportKafka,
			TransportOutbox,
		)
	}

	if c.Bot.Notifications.TimeoutSec <= 0 {
		return errors.New("bot.notifications.timeout_sec must be greater than zero")
	}

	return nil
}

func (c *BotKafkaConfig) validate() error {
	if len(c.Brokers) == 0 {
		return errors.New("bot.notifications.kafka.brokers is required")
	}

	if _, err := contracts.NewTopicResolver(c.EventTopics); err != nil {
		return fmt.Errorf("bot.notifications.kafka.event_topics is invalid: %w", err)
	}

	if c.ClientID == "" {
		return errors.New("bot.notifications.kafka.client_id is required")
	}

	if c.SchemaRegistryURL == "" {
		return errors.New("bot.notifications.kafka.schema_registry_url is required")
	}

	if c.DialTimeoutSec <= 0 {
		return errors.New("bot.notifications.kafka.dial_timeout_sec must be greater than zero")
	}

	if c.WriteTimeoutSec <= 0 {
		return errors.New("bot.notifications.kafka.write_timeout_sec must be greater than zero")
	}

	if c.BatchTimeoutMs <= 0 {
		return errors.New("bot.notifications.kafka.batch_timeout_ms must be greater than zero")
	}

	switch c.RequiredAcks {
	case KafkaRequiredAcksOne, KafkaRequiredAcksAll:
		return nil
	default:
		return fmt.Errorf(
			"bot.notifications.kafka.required_acks must be either %q or %q",
			KafkaRequiredAcksOne,
			KafkaRequiredAcksAll,
		)
	}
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

func normalizeStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}

	normalized := make(map[string]string, len(values))
	for key, value := range values {
		normalized[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}

	return normalized
}
