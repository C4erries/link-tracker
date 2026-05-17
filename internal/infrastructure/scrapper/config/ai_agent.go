package config

import (
	"errors"
	"strings"
)

const (
	DefaultAIAgentEnabled           = false
	DefaultAIAgentTopic             = "link.raw-updates"
	DefaultAIAgentClientID          = "scrapper-raw-updates-producer"
	DefaultAIAgentDialTimeoutSec    = 5
	DefaultAIAgentWriteTimeoutSec   = 5
	DefaultAIAgentBatchTimeoutMs    = 100
	DefaultAIAgentRequiredAcks      = KafkaRequiredAcksOne
	DefaultAIAgentSchemaRegistryURL = "http://localhost:8085"
)

type AIAgentConfig struct {
	Enabled           bool     `mapstructure:"enabled"`
	Brokers           []string `mapstructure:"brokers"`
	Topic             string   `mapstructure:"topic"`
	ClientID          string   `mapstructure:"client_id"`
	DialTimeoutSec    int      `mapstructure:"dial_timeout_sec"`
	WriteTimeoutSec   int      `mapstructure:"write_timeout_sec"`
	BatchTimeoutMs    int      `mapstructure:"batch_timeout_ms"`
	RequiredAcks      string   `mapstructure:"required_acks"`
	SchemaRegistryURL string   `mapstructure:"schema_registry_url"`
}

func (c *AIAgentConfig) normalize() {
	c.Topic = strings.TrimSpace(c.Topic)
	c.ClientID = strings.TrimSpace(c.ClientID)
	c.RequiredAcks = strings.ToLower(strings.TrimSpace(c.RequiredAcks))
	c.SchemaRegistryURL = strings.TrimSpace(c.SchemaRegistryURL)
	c.Brokers = normalizeStrings(c.Brokers)
}

func (c *AIAgentConfig) validate() error {
	if !c.Enabled {
		return nil
	}

	if len(c.Brokers) == 0 {
		return errors.New("ai_agent.brokers is required when ai_agent.enabled is true")
	}

	if c.Topic == "" {
		return errors.New("ai_agent.topic is required when ai_agent.enabled is true")
	}

	if c.ClientID == "" {
		return errors.New("ai_agent.client_id is required when ai_agent.enabled is true")
	}

	if c.SchemaRegistryURL == "" {
		return errors.New("ai_agent.schema_registry_url is required when ai_agent.enabled is true")
	}

	if c.DialTimeoutSec <= 0 {
		return errors.New("ai_agent.dial_timeout_sec must be greater than zero")
	}

	if c.WriteTimeoutSec <= 0 {
		return errors.New("ai_agent.write_timeout_sec must be greater than zero")
	}

	if c.BatchTimeoutMs <= 0 {
		return errors.New("ai_agent.batch_timeout_ms must be greater than zero")
	}

	switch c.RequiredAcks {
	case KafkaRequiredAcksOne, KafkaRequiredAcksAll:
		return nil
	default:
		return errors.New("ai_agent.required_acks must be either \"one\" or \"all\"")
	}
}
