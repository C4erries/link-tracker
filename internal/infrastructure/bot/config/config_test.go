package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	config "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
)

func TestLoadFromEnv(t *testing.T) {
	tests := []struct {
		name        string
		token       string
		timeout     string
		wantCfg     config.Config
		wantErrText string
	}{
		{
			name:        "empty token returns error",
			token:       "",
			timeout:     "",
			wantErrText: "app_telegram_token env is empty",
		},
		{
			name:    "token with default timeout",
			token:   "token-1",
			timeout: "",
			wantCfg: config.Config{
				Token:          "token-1",
				PollTimeoutSec: config.DefaultPollTimeoutSec,
			},
		},
		{
			name:    "token with custom timeout",
			token:   "token-2",
			timeout: "15",
			wantCfg: config.Config{
				Token:          "token-2",
				PollTimeoutSec: 15,
			},
		},
		{
			name:        "invalid timeout returns error",
			token:       "token-3",
			timeout:     "abc",
			wantErrText: "invalid syntax",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_TELEGRAM_TOKEN", tt.token)
			t.Setenv("APP_POLL_TIMEOUT_SEC", tt.timeout)

			got, err := config.LoadFromEnv()

			if tt.wantErrText != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErrText)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantCfg, got)
		})
	}
}
