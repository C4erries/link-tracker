package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

var botConfigKeys = []string{
	"telegram.enabled",
	"telegram.token",
	"telegram.poll_timeout_sec",
	"http.addr",
	"grpc.addr",
	"scrapper.transport",
	"scrapper.timeout_sec",
	"scrapper.http.base_url",
	"scrapper.grpc.target",
	"storage.session.ttl",
	"storage.session.max_size",
}

func loadWithViper() (Config, error) {
	v := viper.New()

	setBotDefaults(v)
	setBotEnvBindings(v)

	if err := readConfigFileIfExists(v, ConfigPathEnvKey, DefaultConfigPath); err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal bot config: %w", err)
	}

	return cfg, nil
}

func setBotDefaults(v *viper.Viper) {
	v.SetDefault("telegram.enabled", DefaultTelegramEnabled)
	v.SetDefault("telegram.poll_timeout_sec", DefaultPollTimeoutSec)
	v.SetDefault("http.addr", DefaultHTTPAddr)
	v.SetDefault("grpc.addr", DefaultGRPCAddr)
	v.SetDefault("scrapper.transport", DefaultScrapperTransport)
	v.SetDefault("scrapper.timeout_sec", DefaultScrapperTimeoutSec)
	v.SetDefault("scrapper.http.base_url", DefaultScrapperBaseURL)
	v.SetDefault("scrapper.grpc.target", DefaultScrapperGRPCTarget)
	v.SetDefault("storage.session.ttl", DefaultSessionTTL)
	v.SetDefault("storage.session.max_size", DefaultSessionMaxSize)
}

func setBotEnvBindings(v *viper.Viper) {
	v.SetEnvPrefix("APP_BOT")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	for _, key := range botConfigKeys {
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
