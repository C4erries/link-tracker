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
	DefaultBatchSize          = 500
	DefaultWorkers            = 4
	DefaultGRPCAddr           = ":8091"
	DefaultBotTransport       = TransportHTTP
	DefaultBotGRPCTarget      = "localhost:8090"
	DefaultDBAccessType       = AccessTypeMemory
	DefaultPostgresPort       = 5432
	DefaultPostgresSSLMode    = "disable"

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
	DB        DBConfig        `mapstructure:"db"`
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
	BatchSize        int `mapstructure:"batch_size"`
	Workers          int `mapstructure:"workers"`
}

type DBConfig struct {
	AccessType AccessType     `mapstructure:"access_type"`
	Postgres   PostgresConfig `mapstructure:"postgres"`
}

type AccessType string

const (
	AccessTypeMemory   AccessType = "memory"
	AccessTypeSQL      AccessType = "sql"
	AccessTypeSquirrel AccessType = "squirrel"
)

type PostgresConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Database string `mapstructure:"database"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"` //nolint:gosec // password is provided via runtime config/env
	SSLMode  string `mapstructure:"ssl_mode"`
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
	c.HTTP.Addr = strings.TrimSpace(c.HTTP.Addr)
	c.GRPC.Addr = strings.TrimSpace(c.GRPC.Addr)
	c.Bot.Transport = strings.ToLower(strings.TrimSpace(c.Bot.Transport))
	c.Bot.HTTP.BaseURL = strings.TrimSpace(c.Bot.HTTP.BaseURL)
	c.Bot.GRPC.Target = strings.TrimSpace(c.Bot.GRPC.Target)
	c.Metadata.GitHub.BaseURL = strings.TrimSpace(c.Metadata.GitHub.BaseURL)
	c.Metadata.GitHub.Token = strings.TrimSpace(c.Metadata.GitHub.Token)
	c.Metadata.StackOverflow.BaseURL = strings.TrimSpace(c.Metadata.StackOverflow.BaseURL)
	c.DB.AccessType = AccessType(strings.ToLower(strings.TrimSpace(string(c.DB.AccessType))))
	c.DB.Postgres.Host = strings.TrimSpace(c.DB.Postgres.Host)
	c.DB.Postgres.Database = strings.TrimSpace(c.DB.Postgres.Database)
	c.DB.Postgres.User = strings.TrimSpace(c.DB.Postgres.User)
	c.DB.Postgres.Password = strings.TrimSpace(c.DB.Postgres.Password)
	c.DB.Postgres.SSLMode = strings.ToLower(strings.TrimSpace(c.DB.Postgres.SSLMode))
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
		return errors.New("bot.timeout_sec must be greater than zero")
	}

	if c.Metadata.TimeoutSec <= 0 {
		return errors.New("metadata.timeout_sec must be greater than zero")
	}

	if c.Scheduler.CheckIntervalSec <= 0 {
		return errors.New("scheduler.check_interval_sec must be greater than zero")
	}

	if c.Scheduler.BatchSize < 50 || c.Scheduler.BatchSize > 500 {
		return errors.New("scheduler.batch_size must be between 50 and 500")
	}

	if c.Scheduler.Workers <= 0 {
		return errors.New("scheduler.workers must be greater than zero")
	}

	if err := c.validateDB(); err != nil {
		return err
	}

	return nil
}

func (c *Config) validateDB() error {
	switch c.DB.AccessType {
	case AccessTypeMemory:
		return nil
	case AccessTypeSQL, AccessTypeSquirrel:
		if c.DB.Postgres.Host == "" {
			return errors.New("db.postgres.host is required")
		}

		if c.DB.Postgres.Port <= 0 {
			return errors.New("db.postgres.port must be greater than zero")
		}

		if c.DB.Postgres.Database == "" {
			return errors.New("db.postgres.database is required")
		}

		if c.DB.Postgres.User == "" {
			return errors.New("db.postgres.user is required")
		}

		if c.DB.Postgres.Password == "" {
			return errors.New("db.postgres.password is required")
		}

		if c.DB.Postgres.SSLMode == "" {
			return errors.New("db.postgres.ssl_mode is required")
		}

		return nil
	default:
		return fmt.Errorf(
			"db.access_type must be one of %q, %q or %q",
			AccessTypeMemory,
			AccessTypeSQL,
			AccessTypeSquirrel,
		)
	}
}
