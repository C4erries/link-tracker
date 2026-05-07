package telegram_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
)

type blackboxProvideTrackURLStub struct{}

func (s blackboxProvideTrackURLStub) Handle(
	_ context.Context,
	_ command.ProcessTrackInputCommand,
) (command.ProcessTrackInputResult, error) {
	return command.ProcessTrackInputResult{Status: command.ProcessTrackInputStatusNoActiveFlow}, nil
}

type blackboxRegisterChatStub struct{}

func (s blackboxRegisterChatStub) Handle(_ context.Context, _ command.RegisterChatCommand) error {
	return nil
}

type blackboxClient struct {
	updates tgbotapi.UpdatesChannel

	mu   sync.Mutex
	sent []telegram.OutgoingMessage
}

func newBlackboxTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func (c *blackboxClient) GetUpdates(_ int) (tgbotapi.UpdatesChannel, error) {
	return c.updates, nil
}

func (c *blackboxClient) SendMessage(om telegram.OutgoingMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.sent = append(c.sent, om)

	return nil
}

func (c *blackboxClient) StopReceivingUpdates() {}

func (c *blackboxClient) Sent() []telegram.OutgoingMessage {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := make([]telegram.OutgoingMessage, len(c.sent))
	copy(out, c.sent)

	return out
}

func TestBlackBoxBotScenarios(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		updateText   string
		wantContains []string
	}{
		{
			name:       "start command",
			updateText: "/start",
			wantContains: []string{
				"/help",
			},
		},
		{
			name:       "help command",
			updateText: "/help",
			wantContains: []string{
				"/start",
				"/help",
			},
		},
		{
			name:       "unknown command",
			updateText: "/unsupported",
			wantContains: []string{
				"Неизвестная команда",
				"/help",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			startHandler, err := handlers.NewStartHandler(blackboxRegisterChatStub{})
			require.NoError(t, err)

			registry := telegram.NewCommandRegistry()

			unknownHandler, err := handlers.NewUnknownHandler(
				blackboxProvideTrackURLStub{},
			)
			require.NoError(t, err)

			helpHandler, err := handlers.NewHelpHandler(registry)
			require.NoError(t, err)

			require.NoError(t, registry.Register(telegram.CommandTypeStart, telegram.CommandSpec{Description: "start"}, startHandler))
			require.NoError(t, registry.Register(telegram.CommandTypeHelp, telegram.CommandSpec{Description: "help"}, helpHandler))
			require.NoError(t, registry.SetUnknownHandler(unknownHandler))

			dispatcher, err := telegram.NewDispatcher(newBlackboxTestLogger(), registry)
			require.NoError(t, err)

			chatID := int64(1001)
			client := &blackboxClient{
				updates: closedUpdatesChannel([]tgbotapi.Update{
					telegramUpdate(1, chatID, tt.updateText),
				}),
			}

			runner, err := telegram.NewRunner(newBlackboxTestLogger(), client, dispatcher)
			require.NoError(t, err)

			err = runner.Run(context.Background())
			require.NoError(t, err)

			sent := client.Sent()
			require.Len(t, sent, 1)
			assert.Equal(t, chatID, sent[0].ChatID)

			for _, part := range tt.wantContains {
				assert.Contains(t, sent[0].Text, part)
			}
		})
	}
}

func telegramUpdate(updateID int, chatID int64, text string) tgbotapi.Update {
	return tgbotapi.Update{
		UpdateID: updateID,
		Message: &tgbotapi.Message{
			MessageID: updateID + 100,
			Text:      text,
			Chat: &tgbotapi.Chat{
				ID: chatID,
			},
		},
	}
}

func closedUpdatesChannel(updates []tgbotapi.Update) tgbotapi.UpdatesChannel {
	rawCh := make(chan tgbotapi.Update, len(updates))
	for _, upd := range updates {
		rawCh <- upd
	}

	close(rawCh)

	return tgbotapi.UpdatesChannel(rawCh)
}
