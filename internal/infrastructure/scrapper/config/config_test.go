package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	config "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
)

func TestLoad(t *testing.T) {
	t.Run("loads defaults when file is missing", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.Config{
			HTTP: config.HTTPConfig{
				Addr: config.DefaultHTTPAddr,
			},
			GRPC: config.GRPCConfig{
				Addr: config.DefaultGRPCAddr,
			},
			Bot: config.BotConfig{
				Transport:  config.DefaultBotTransport,
				TimeoutSec: config.DefaultBotTimeoutSec,
				HTTP: config.BotHTTPConfig{
					BaseURL: config.DefaultBotBaseURL,
				},
				GRPC: config.BotGRPCConfig{
					Target: config.DefaultBotGRPCTarget,
				},
			},
			Metadata: config.MetadataConfig{
				TimeoutSec: config.DefaultMetadataTimeoutSec,
			},
			Scheduler: config.SchedulerConfig{
				CheckIntervalSec: config.DefaultCheckIntervalSec,
				BatchSize:        config.DefaultBatchSize,
				Workers:          config.DefaultWorkers,
			},
			DB: config.DBConfig{
				AccessType: config.DefaultDBAccessType,
				Postgres: config.PostgresConfig{
					Port:    config.DefaultPostgresPort,
					SSLMode: config.DefaultPostgresSSLMode,
				},
			},
		}, got)
	})

	t.Run("env overrides yaml", func(t *testing.T) {
		configFilePath := filepath.Join(t.TempDir(), "scrapper.yaml")
		writeFile(t, configFilePath, `
http:
  addr: ":9101"
bot:
  http:
    base_url: http://localhost:9090
  timeout_sec: 4
metadata:
  timeout_sec: 8
  github:
    base_url: https://api.github.com
    token: yaml-token
  stackoverflow:
    base_url: https://api.stackexchange.com/2.3
scheduler:
  check_interval_sec: 33
  batch_size: 120
  workers: 6
`)

		t.Setenv(config.ConfigPathEnvKey, configFilePath)
		t.Setenv("APP_SCRAPPER_BOT_TIMEOUT_SEC", "12")
		t.Setenv("APP_SCRAPPER_METADATA_GITHUB_TOKEN", "env-token")

		got, err := config.Load()
		require.NoError(t, err)
		assert.Equal(t, config.Config{
			HTTP: config.HTTPConfig{
				Addr: ":9101",
			},
			GRPC: config.GRPCConfig{
				Addr: config.DefaultGRPCAddr,
			},
			Bot: config.BotConfig{
				Transport:  config.DefaultBotTransport,
				TimeoutSec: 12,
				HTTP: config.BotHTTPConfig{
					BaseURL: "http://localhost:9090",
				},
				GRPC: config.BotGRPCConfig{
					Target: config.DefaultBotGRPCTarget,
				},
			},
			Metadata: config.MetadataConfig{
				TimeoutSec: 8,
				GitHub: config.GitHubMetadataConfig{
					BaseURL: "https://api.github.com",
					Token:   "env-token",
				},
				StackOverflow: config.StackOverflowConfig{
					BaseURL: "https://api.stackexchange.com/2.3",
				},
			},
			Scheduler: config.SchedulerConfig{
				CheckIntervalSec: 33,
				BatchSize:        120,
				Workers:          6,
			},
			DB: config.DBConfig{
				AccessType: config.DefaultDBAccessType,
				Postgres: config.PostgresConfig{
					Port:    config.DefaultPostgresPort,
					SSLMode: config.DefaultPostgresSSLMode,
				},
			},
		}, got)
	})

	t.Run("invalid interval returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_SCHEDULER_CHECK_INTERVAL_SEC", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "scheduler.check_interval_sec must be greater than zero")
	})

	t.Run("invalid batch size returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_SCHEDULER_BATCH_SIZE", "49")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "scheduler.batch_size must be between 50 and 500")
	})

	t.Run("invalid workers returns error", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_SCHEDULER_WORKERS", "0")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "scheduler.workers must be greater than zero")
	})

	t.Run("grpc transport requires grpc target", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_BOT_TRANSPORT", "grpc")
		t.Setenv("APP_SCRAPPER_BOT_GRPC_TARGET", "   ")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bot.grpc.target is required")
	})

	t.Run("sql access type requires postgres config", func(t *testing.T) {
		t.Setenv(config.ConfigPathEnvKey, filepath.Join(t.TempDir(), "missing.yaml"))
		t.Setenv("APP_SCRAPPER_DB_ACCESS_TYPE", "sql")

		_, err := config.Load()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db.postgres.host is required")
	})
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()

	err := os.WriteFile(path, []byte(body), 0o600)
	require.NoError(t, err)
}
