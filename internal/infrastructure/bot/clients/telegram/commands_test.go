package client_test

import (
	"errors"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	telegramclient "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/clients/telegram"
	clienttesttools "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/clients/telegram/testtools"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/testtools"
)

func TestClientSetMyCommands(t *testing.T) {
	t.Parallel()

	requestErr := errors.New("request failed")

	tests := []struct {
		name            string
		requestErr      error
		wantErrContains string
	}{
		{
			name: "success",
		},
		{
			name:            "request error wrapped",
			requestErr:      requestErr,
			wantErrContains: "telegram set commands request",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			called := false
			client, err := telegramclient.NewClientWithFactory(
				config.Config{
					Telegram: config.TelegramConfig{
						Token:          "token",
						PollTimeoutSec: 10,
					},
				},
				testtools.NewTestLogger(),
				func(_ string) (telegramclient.BotAPI, error) {
					return &clienttesttools.FakeBotAPI{
						RequestFn: func(chattable tgbotapi.Chattable) (*tgbotapi.APIResponse, error) {
							called = true

							cfg, ok := chattable.(tgbotapi.SetMyCommandsConfig)
							require.True(t, ok)
							require.NotEmpty(t, cfg.Commands)

							return &tgbotapi.APIResponse{Ok: true}, tt.requestErr
						},
					}, nil
				},
			)
			require.NoError(t, err)

			err = client.SetMyCommands([]tgbotapi.BotCommand{
				{Command: "start", Description: "start"},
				{Command: "help", Description: "help"},
			})

			require.True(t, called)

			if tt.wantErrContains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErrContains)
				assert.ErrorIs(t, err, tt.requestErr)

				return
			}

			require.NoError(t, err)
		})
	}
}
