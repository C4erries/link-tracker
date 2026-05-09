package config

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	DefaultPollTimeoutSec     = 60
	DefaultTelegramEnabled    = true
	DefaultScrapperBaseURL    = "http://localhost:8081"
	DefaultScrapperTimeoutSec = 10
	DefaultHTTPAddr           = ":8080"
	DefaultGRPCAddr           = ":8090"
	DefaultScrapperTransport  = TransportHTTP
	DefaultScrapperGRPCTarget = "localhost:8091"

	DefaultSessionTTL     = 30 * time.Minute
	DefaultSessionMaxSize = 10_000

	DefaultConfigPath = "configs/bot.yaml"
	ConfigPathEnvKey  = "APP_BOT_CONFIG_PATH"
)

const (
	TransportHTTP = "http"
	TransportGRPC = "grpc"
)

type Config struct {
	Telegram TelegramConfig `mapstructure:"telegram"`
	HTTP     HTTPConfig     `mapstructure:"http"`
	GRPC     GRPCConfig     `mapstructure:"grpc"`
	Scrapper ScrapperConfig `mapstructure:"scrapper"`
	Storage  StorageConfig  `mapstructure:"storage"`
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
	Addr string `mapstructure:"addr"`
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

	switch c.Scrapper.Transport {
	case TransportHTTP:
		if c.Scrapper.HTTP.BaseURL == "" {
			return errors.New("scrapper.http.base_url is required")
		}

		if c.HTTP.Addr == "" {
			return errors.New("http.addr is required")
		}
	case TransportGRPC:
		if c.Scrapper.GRPC.Target == "" {
			return errors.New("scrapper.grpc.target is required")
		}

		if c.GRPC.Addr == "" {
			return errors.New("grpc.addr is required")
		}
	default:
		return fmt.Errorf("scrapper.transport must be either %q or %q", TransportHTTP, TransportGRPC)
	}

	return nil
}
