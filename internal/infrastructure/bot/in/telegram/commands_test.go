package telegram_test

import (
	"errors"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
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
			client, err := telegram.NewClientWithFactory(
				config.Config{Token: "token", PollTimeoutSec: 10},
				testtools.NewTestLogger(),
				func(_ string) (telegram.BotAPI, error) {
					return &testtools.FakeBotAPI{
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

			registry := telegram.NewCommandRegistry()
			require.NoError(t, registry.Register(telegram.CommandTypeStart, telegram.CommandSpec{Description: "start"}, testtools.NoopHandler{}))
			require.NoError(t, registry.Register(telegram.CommandTypeHelp, telegram.CommandSpec{Description: "help"}, testtools.NoopHandler{}))
			require.NoError(t, registry.SetUnknownHandler(testtools.NoopHandler{}))

			err = client.SetMyCommands(registry)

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
