package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

var scrapperConfigKeys = []string{
	"http.addr",
	"grpc.addr",
	"bot.transport",
	"bot.timeout_sec",
	"bot.http.base_url",
	"bot.grpc.target",
	"metadata.timeout_sec",
	"metadata.github.base_url",
	"metadata.github.token",
	"metadata.stackoverflow.base_url",
	"scheduler.check_interval_sec",
	"scheduler.batch_size",
	"scheduler.workers",
	"db.access_type",
	"db.postgres.host",
	"db.postgres.port",
	"db.postgres.database",
	"db.postgres.user",
	"db.postgres.password",
	"db.postgres.ssl_mode",
}

func loadWithViper() (Config, error) {
	v := viper.New()

	setScrapperDefaults(v)
	setScrapperEnvBindings(v)

	if err := readConfigFileIfExists(v, ConfigPathEnvKey, DefaultConfigPath); err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal scrapper config: %w", err)
	}

	return cfg, nil
}

func setScrapperDefaults(v *viper.Viper) {
	v.SetDefault("http.addr", DefaultHTTPAddr)
	v.SetDefault("grpc.addr", DefaultGRPCAddr)
	v.SetDefault("bot.transport", DefaultBotTransport)
	v.SetDefault("bot.timeout_sec", DefaultBotTimeoutSec)
	v.SetDefault("bot.http.base_url", DefaultBotBaseURL)
	v.SetDefault("bot.grpc.target", DefaultBotGRPCTarget)
	v.SetDefault("metadata.timeout_sec", DefaultMetadataTimeoutSec)
	v.SetDefault("scheduler.check_interval_sec", DefaultCheckIntervalSec)
	v.SetDefault("scheduler.batch_size", DefaultBatchSize)
	v.SetDefault("scheduler.workers", DefaultWorkers)
	v.SetDefault("db.access_type", DefaultDBAccessType)
	v.SetDefault("db.postgres.port", DefaultPostgresPort)
	v.SetDefault("db.postgres.ssl_mode", DefaultPostgresSSLMode)
}

func setScrapperEnvBindings(v *viper.Viper) {
	v.SetEnvPrefix("APP_SCRAPPER")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	for _, key := range scrapperConfigKeys {
		_ = v.BindEnv(key)
	}
}

func readConfigFileIfExists(v *viper.Viper, pathEnvKey, defaultPath string) error {
	configPath := strings.TrimSpace(os.Getenv(pathEnvKey))
	if configPath == "" {
		configPath = defaultPath
	}

	configPath = filepath.Clean(configPath)

	//nolint:gosec // config path is controlled by runtime configuration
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
