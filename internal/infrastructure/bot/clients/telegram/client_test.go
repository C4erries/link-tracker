package client_test

import (
	"errors"
	"log/slog"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	telegramclient "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/clients/telegram"
	clienttesttools "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/clients/telegram/testtools"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/testtools"
)

func TestNewClientWithFactory(t *testing.T) {
	t.Parallel()

	factoryErr := errors.New("factory failed")
	errFactoryNotCalled := errors.New("factory must not be called")

	tests := []struct {
		name            string
		cfg             config.Config
		logger          *slog.Logger
		factory         func(string) (telegramclient.BotAPI, error)
		wantErrContains string
		wantErrIs       error
	}{
		{
			name:            "nil logger",
			cfg:             newClientConfig("token", 10),
			logger:          nil,
			factory:         func(_ string) (telegramclient.BotAPI, error) { return nil, errFactoryNotCalled },
			wantErrContains: "logger is nil",
		},
		{
			name:            "empty token",
			cfg:             newClientConfig("", 10),
			logger:          testtools.NewTestLogger(),
			factory:         func(_ string) (telegramclient.BotAPI, error) { return nil, errFactoryNotCalled },
			wantErrContains: "token is empty",
		},
		{
			name:            "nil factory",
			cfg:             newClientConfig("token", 10),
			logger:          testtools.NewTestLogger(),
			factory:         nil,
			wantErrContains: "factory is nil",
		},
		{
			name:   "factory error wrapped",
			cfg:    newClientConfig("token", 10),
			logger: testtools.NewTestLogger(),
			factory: func(_ string) (telegramclient.BotAPI, error) {
				return nil, factoryErr
			},
			wantErrContains: "create telegram api",
			wantErrIs:       factoryErr,
		},
		{
			name:   "success",
			cfg:    newClientConfig("token", 12),
			logger: testtools.NewTestLogger(),
			factory: func(_ string) (telegramclient.BotAPI, error) {
				return &clienttesttools.FakeBotAPI{}, nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := testtools.NewTestLogger()
			if tt.logger == nil {
				logger = nil
			}

			client, err := telegramclient.NewClientWithFactory(tt.cfg, logger, tt.factory)
			if tt.wantErrContains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErrContains)

				if tt.wantErrIs != nil {
					require.ErrorIs(t, err, tt.wantErrIs)
				}

				assert.Nil(t, client)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, client)
		})
	}
}

func TestNewClientWithFactoryPassesTokenToFactory(t *testing.T) {
	t.Parallel()

	wantToken := "token-value"
	calledWith := ""

	factory := func(token string) (telegramclient.BotAPI, error) {
		calledWith = token
		return &clienttesttools.FakeBotAPI{}, nil
	}

	client, err := telegramclient.NewClientWithFactory(
		newClientConfig(wantToken, 10),
		testtools.NewTestLogger(),
		factory,
	)
	require.NoError(t, err)
	require.NotNil(t, client)
	assert.Equal(t, wantToken, calledWith)
}

func TestClientGetUpdates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		offset      int
		pollTimeout int
		wantTimeout int
	}{
		{
			name:        "custom timeout",
			offset:      123,
			pollTimeout: 45,
			wantTimeout: 45,
		},
		{
			name:        "default timeout when non-positive",
			offset:      1,
			pollTimeout: 0,
			wantTimeout: config.DefaultPollTimeoutSec,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			updates := make(tgbotapi.UpdatesChannel)
			gotCfg := tgbotapi.UpdateConfig{}

			client, err := telegramclient.NewClientWithFactory(
				newClientConfig("token", tt.pollTimeout),
				testtools.NewTestLogger(),
				func(_ string) (telegramclient.BotAPI, error) {
					return &clienttesttools.FakeBotAPI{
						GetUpdatesChanFn: func(cfg tgbotapi.UpdateConfig) tgbotapi.UpdatesChannel {
							gotCfg = cfg
							return updates
						},
					}, nil
				},
			)
			require.NoError(t, err)

			got, err := client.GetUpdates(tt.offset)
			require.NoError(t, err)
			assert.Equal(t, updates, got)
			assert.Equal(t, tt.offset, gotCfg.Offset)
			assert.Equal(t, tt.wantTimeout, gotCfg.Timeout)
		})
	}
}

func TestClientSendMessage(t *testing.T) {
	t.Parallel()

	sendErr := errors.New("send failed")

	tests := []struct {
		name      string
		out       telegram.OutgoingMessage
		mockErr   error
		wantError error
	}{
		{
			name: "success",
			out:  telegram.OutgoingMessage{ChatID: 1, Text: "hello"},
		},
		{
			name:      "send error",
			out:       telegram.OutgoingMessage{ChatID: 2, Text: "hello"},
			mockErr:   sendErr,
			wantError: sendErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gotMessageConfig := tgbotapi.MessageConfig{}

			client, err := telegramclient.NewClientWithFactory(
				newClientConfig("token", 10),
				testtools.NewTestLogger(),
				func(_ string) (telegramclient.BotAPI, error) {
					return &clienttesttools.FakeBotAPI{
						SendFn: func(chattable tgbotapi.Chattable) (tgbotapi.Message, error) {
							messageConfig, ok := chattable.(tgbotapi.MessageConfig)
							require.True(t, ok)

							gotMessageConfig = messageConfig

							return tgbotapi.Message{}, tt.mockErr
						},
					}, nil
				},
			)
			require.NoError(t, err)

			err = client.SendMessage(tt.out)
			if tt.wantError != nil {
				require.Error(t, err)
				require.ErrorIs(t, err, tt.wantError)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.out.ChatID, gotMessageConfig.ChatID)
			assert.Equal(t, tt.out.Text, gotMessageConfig.Text)
		})
	}
}

func newClientConfig(token string, pollTimeoutSec int) config.Config {
	return config.Config{
		Telegram: config.TelegramConfig{
			Token:          token,
			PollTimeoutSec: pollTimeoutSec,
		},
	}
}
