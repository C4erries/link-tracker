package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	config "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
)

func TestLoad(t *testing.T) {
	t.Run("telegram token is required", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "app_bot_telegram_token is required")
	})

	t.Run("loads from env with defaults", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token-1")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.Config{
			Telegram: config.TelegramConfig{
				Enabled:        config.DefaultTelegramEnabled,
				Token:          "token-1",
				PollTimeoutSec: config.DefaultPollTimeoutSec,
			},
			HTTP: config.HTTPConfig{
				Addr: config.DefaultHTTPAddr,
			},
			GRPC: config.GRPCConfig{
				Addr: config.DefaultGRPCAddr,
			},
			Scrapper: config.ScrapperConfig{
				Transport:  config.DefaultScrapperTransport,
				TimeoutSec: config.DefaultScrapperTimeoutSec,
				HTTP: config.ScrapperHTTPConfig{
					BaseURL: config.DefaultScrapperBaseURL,
				},
				GRPC: config.ScrapperGRPCConfig{
					Target: config.DefaultScrapperGRPCTarget,
				},
			},
			Storage: config.StorageConfig{
				Session: config.SessionStorageConfig{
					TTL:     config.DefaultSessionTTL,
					MaxSize: config.DefaultSessionMaxSize,
				},
			},
		}, got)
	})

	t.Run("env overrides yaml", func(t *testing.T) {
		configFilePath := filepath.Join(t.TempDir(), "bot.yaml")
		writeFile(t, configFilePath, `
telegram:
  token: yaml-token
  poll_timeout_sec: 40
scrapper:
  http:
    base_url: http://localhost:9010
  timeout_sec: 9
http:
  addr: ":9100"
`)

		t.Setenv(config.ConfigPathEnvKey, configFilePath)
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "env-token")
		t.Setenv("APP_BOT_TELEGRAM_POLL_TIMEOUT_SEC", "12")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.Config{
			Telegram: config.TelegramConfig{
				Enabled:        config.DefaultTelegramEnabled,
				Token:          "env-token",
				PollTimeoutSec: 12,
			},
			HTTP: config.HTTPConfig{
				Addr: ":9100",
			},
			GRPC: config.GRPCConfig{
				Addr: config.DefaultGRPCAddr,
			},
			Scrapper: config.ScrapperConfig{
				Transport:  config.DefaultScrapperTransport,
				TimeoutSec: 9,
				HTTP: config.ScrapperHTTPConfig{
					BaseURL: "http://localhost:9010",
				},
				GRPC: config.ScrapperGRPCConfig{
					Target: config.DefaultScrapperGRPCTarget,
				},
			},
			Storage: config.StorageConfig{
				Session: config.SessionStorageConfig{
					TTL:     config.DefaultSessionTTL,
					MaxSize: config.DefaultSessionMaxSize,
				},
			},
		}, got)
	})

	t.Run("invalid env number returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_TELEGRAM_POLL_TIMEOUT_SEC", "abc")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unmarshal bot config")
	})

	t.Run("grpc transport requires grpc target", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "token")
		t.Setenv("APP_BOT_SCRAPPER_TRANSPORT", "grpc")
		t.Setenv("APP_BOT_SCRAPPER_GRPC_TARGET", "   ")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "scrapper.grpc.target is required")
	})

	t.Run("token is optional when telegram is disabled", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_BOT_TELEGRAM_ENABLED", "false")
		t.Setenv("APP_BOT_TELEGRAM_TOKEN", "")

		_, err := config.Load()
		require.NoError(t, err)
	})
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()

	err := os.WriteFile(path, []byte(body), 0o600)
	require.NoError(t, err)
}
