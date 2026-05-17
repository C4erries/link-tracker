package config

import (
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

const (
	DefaultConfigPath = "configs/scrapper.yaml"
	ConfigPathEnvKey  = "APP_SCRAPPER_CONFIG_PATH"
)

type Config struct {
	API         APIConfig          `mapstructure:"api"`
	HTTP        HTTPConfig         `mapstructure:"http"`
	GRPC        GRPCConfig         `mapstructure:"grpc"`
	Bot         BotConfig          `mapstructure:"bot"`
	AIAgent     AIAgentConfig      `mapstructure:"ai_agent"`
	Metadata    MetadataConfig     `mapstructure:"metadata"`
	Scheduler   SchedulerConfig    `mapstructure:"scheduler"`
	DB          DBConfig           `mapstructure:"db"`
	Cache       CacheConfig        `mapstructure:"cache"`
	Reliability reliability.Config `mapstructure:"reliability"`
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
	c.API.normalize()
	c.HTTP.normalize()
	c.GRPC.normalize()
	c.Bot.normalize()
	c.AIAgent.normalize()
	c.Metadata.normalize()
	c.DB.normalize()
	c.Cache.normalize()
}

func (c *Config) validate() error {
	if err := c.validateIncomingAPI(); err != nil {
		return err
	}

	if err := c.validateBotNotifications(); err != nil {
		return err
	}

	if err := c.Metadata.validate(); err != nil {
		return err
	}

	if err := c.Scheduler.validate(); err != nil {
		return err
	}

	if c.Bot.Notifications.Transport == TransportOutbox {
		if err := c.Scheduler.Outbox.validate(); err != nil {
			return err
		}
	}

	if err := c.DB.validate(); err != nil {
		return err
	}

	if err := c.Cache.validate(); err != nil {
		return err
	}

	if err := c.Reliability.Validate(); err != nil {
		return fmt.Errorf("reliability: %w", err)
	}

	if err := c.HTTP.RateLimit.Validate(); err != nil {
		return err
	}

	if err := c.AIAgent.validate(); err != nil {
		return err
	}

	return nil
}
