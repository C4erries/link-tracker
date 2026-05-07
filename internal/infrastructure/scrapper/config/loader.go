package config

import (
	"errors"
	"fmt"
	"strings"
)

const (
	DefaultHTTPAddr           = ":8081"
	DefaultBotBaseURL         = "http://localhost:8080"
	DefaultBotTimeoutSec      = 5
	DefaultMetadataTimeoutSec = 3
	DefaultCheckIntervalSec   = 60
	DefaultGRPCAddr           = ":8091"
	DefaultBotTransport       = TransportHTTP
	DefaultBotGRPCTarget      = "localhost:8090"

	DefaultConfigPath = "configs/scrapper.yaml"
	ConfigPathEnvKey  = "APP_SCRAPPER_CONFIG_PATH"
)

const (
	TransportHTTP = "http"
	TransportGRPC = "grpc"
)

type Config struct {
	HTTP      HTTPConfig      `mapstructure:"http"`
	GRPC      GRPCConfig      `mapstructure:"grpc"`
	Bot       BotConfig       `mapstructure:"bot"`
	Metadata  MetadataConfig  `mapstructure:"metadata"`
	Scheduler SchedulerConfig `mapstructure:"scheduler"`
}

type HTTPConfig struct {
	Addr string `mapstructure:"addr"`
}

type GRPCConfig struct {
	Addr string `mapstructure:"addr"`
}

type BotConfig struct {
	Transport  string        `mapstructure:"transport"`
	TimeoutSec int           `mapstructure:"timeout_sec"`
	HTTP       BotHTTPConfig `mapstructure:"http"`
	GRPC       BotGRPCConfig `mapstructure:"grpc"`
}

type BotHTTPConfig struct {
	BaseURL string `mapstructure:"base_url"`
}

type BotGRPCConfig struct {
	Target string `mapstructure:"target"`
}

type MetadataConfig struct {
	TimeoutSec    int                  `mapstructure:"timeout_sec"`
	GitHub        GitHubMetadataConfig `mapstructure:"github"`
	StackOverflow StackOverflowConfig  `mapstructure:"stackoverflow"`
}

type GitHubMetadataConfig struct {
	BaseURL string `mapstructure:"base_url"`
	Token   string `mapstructure:"token"`
}

type StackOverflowConfig struct {
	BaseURL string `mapstructure:"base_url"`
}

type SchedulerConfig struct {
	CheckIntervalSec int `mapstructure:"check_interval_sec"`
}

func Load() (Config, error) {
	cfg, err := loadWithViper()
	if err != nil {
		return Config{}, err
	}

	cfg.normalize()

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func LoadFromEnv() (Config, error) {
	return Load()
}

func (c *Config) normalize() {
	c.HTTP.Addr = strings.TrimSpace(c.HTTP.Addr)
	c.GRPC.Addr = strings.TrimSpace(c.GRPC.Addr)
	c.Bot.Transport = strings.ToLower(strings.TrimSpace(c.Bot.Transport))
	c.Bot.HTTP.BaseURL = strings.TrimSpace(c.Bot.HTTP.BaseURL)
	c.Bot.GRPC.Target = strings.TrimSpace(c.Bot.GRPC.Target)
	c.Metadata.GitHub.BaseURL = strings.TrimSpace(c.Metadata.GitHub.BaseURL)
	c.Metadata.GitHub.Token = strings.TrimSpace(c.Metadata.GitHub.Token)
	c.Metadata.StackOverflow.BaseURL = strings.TrimSpace(c.Metadata.StackOverflow.BaseURL)
}

func (c *Config) validate() error {
	switch c.Bot.Transport {
	case TransportHTTP:
		if c.Bot.HTTP.BaseURL == "" {
			return errors.New("bot.http.base_url is required")
		}

		if c.HTTP.Addr == "" {
			return errors.New("http.addr is required")
		}
	case TransportGRPC:
		if c.Bot.GRPC.Target == "" {
			return errors.New("bot.grpc.target is required")
		}

		if c.GRPC.Addr == "" {
			return errors.New("grpc.addr is required")
		}
	default:
		return fmt.Errorf("bot.transport must be either %q or %q", TransportHTTP, TransportGRPC)
	}

	if c.Bot.TimeoutSec <= 0 {
		return fmt.Errorf("bot.timeout_sec must be greater than zero")
	}

	if c.Metadata.TimeoutSec <= 0 {
		return fmt.Errorf("metadata.timeout_sec must be greater than zero")
	}

	if c.Scheduler.CheckIntervalSec <= 0 {
		return fmt.Errorf("scheduler.check_interval_sec must be greater than zero")
	}

	return nil
}
