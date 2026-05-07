package telegram_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/mocks"
)

func newRunnerTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestNewRunner(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		loggerNil       bool
		clientNil       bool
		dispatcherNil   bool
		wantErrContains string
	}{
		{
			name:            "nil logger",
			loggerNil:       true,
			wantErrContains: "logger is nil",
		},
		{
			name:            "nil client",
			clientNil:       true,
			wantErrContains: "client is nil",
		},
		{
			name:            "nil dispatcher",
			dispatcherNil:   true,
			wantErrContains: "dispatcher is nil",
		},
		{
			name: "success",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				client     telegram.RunnerClient
				dispatcher telegram.RunnerDispatcher
			)

			if !tt.clientNil {
				client = mocks.NewRunnerClient(t)
			}

			if !tt.dispatcherNil {
				dispatcher = mocks.NewRunnerDispatcher(t)
			}

			logger := newRunnerTestLogger()
			if tt.loggerNil {
				logger = nil
			}

			runner, err := telegram.NewRunner(logger, client, dispatcher)
			if tt.wantErrContains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErrContains)
				assert.Nil(t, runner)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, runner)
		})
	}
}

func TestRunnerRun(t *testing.T) {
	t.Parallel()

	getUpdatesErr := errors.New("get updates failed")
	dispatchErr := errors.New("dispatch failed")
	sendErr := errors.New("send failed")

	tests := []struct {
		name            string
		setupCtx        func() context.Context
		updates         []tgbotapi.Update
		closeUpdates    bool
		skipGetUpdates  bool
		getUpdatesErr   error
		dispatchOut     telegram.OutgoingMessage
		dispatchErr     error
		sendErr         error
		expectDispatch  bool
		expectSend      bool
		wantStopCalls   int
		wantErr         error
		wantErrContains string
	}{
		{
			name: "nil context",
			setupCtx: func() context.Context {
				return nil
			},
			skipGetUpdates:  true,
			wantStopCalls:   0,
			wantErrContains: "context is nil",
		},
		{
			name:            "get updates error",
			setupCtx:        context.Background,
			getUpdatesErr:   getUpdatesErr,
			wantStopCalls:   0,
			wantErr:         getUpdatesErr,
			wantErrContains: "get updates",
		},
		{
			name: "context canceled",
			setupCtx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()

				return ctx
			},
			updates:       nil,
			closeUpdates:  false,
			wantStopCalls: 1,
			wantErr:       context.Canceled,
		},
		{
			name:          "updates channel closed",
			setupCtx:      context.Background,
			updates:       nil,
			closeUpdates:  true,
			wantStopCalls: 1,
		},
		{
			name:     "invalid update skipped",
			setupCtx: context.Background,
			updates: []tgbotapi.Update{
				{UpdateID: 1, Message: nil},
			},
			closeUpdates:  true,
			wantStopCalls: 1,
		},
		{
			name:     "dispatch error continues",
			setupCtx: context.Background,
			updates: []tgbotapi.Update{
				validTelegramUpdate(11, 22, "/start", 333),
			},
			closeUpdates:   true,
			expectDispatch: true,
			wantStopCalls:  1,
			dispatchErr:    dispatchErr,
		},
		{
			name:     "send error continues",
			setupCtx: context.Background,
			updates: []tgbotapi.Update{
				validTelegramUpdate(12, 23, "/help", 444),
			},
			closeUpdates:   true,
			expectDispatch: true,
			wantStopCalls:  1,
			dispatchOut: telegram.OutgoingMessage{
				ChatID: 444,
				Text:   "help",
			},
			expectSend: true,
			sendErr:    sendErr,
		},
		{
			name:     "success",
			setupCtx: context.Background,
			updates: []tgbotapi.Update{
				validTelegramUpdate(13, 24, "/help", 555),
			},
			closeUpdates:   true,
			expectDispatch: true,
			wantStopCalls:  1,
			dispatchOut: telegram.OutgoingMessage{
				ChatID: 555,
				Text:   "help",
			},
			expectSend: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := mocks.NewRunnerClient(t)
			dispatcher := mocks.NewRunnerDispatcher(t)

			client.On("StopReceivingUpdates").Return().Maybe()

			if !tt.skipGetUpdates {
				if tt.getUpdatesErr != nil {
					client.On("GetUpdates", 0).Return(tgbotapi.UpdatesChannel(nil), tt.getUpdatesErr).Once()
				} else {
					rawUpdatesChan := make(chan tgbotapi.Update, len(tt.updates))
					for _, u := range tt.updates {
						rawUpdatesChan <- u
					}

					if tt.closeUpdates {
						close(rawUpdatesChan)
					}

					client.On("GetUpdates", 0).Return(tgbotapi.UpdatesChannel(rawUpdatesChan), nil).Once()
				}
			}

			if tt.expectDispatch {
				dispatcher.On("Dispatch", expectedIncomingFromUpdate(&tt.updates[0])).
					Return(tt.dispatchOut, tt.dispatchErr).
					Once()
			}

			if tt.expectSend {
				client.On("SendMessage", tt.dispatchOut).Return(tt.sendErr).Once()
			}

			runner, err := telegram.NewRunner(newRunnerTestLogger(), client, dispatcher)
			require.NoError(t, err)

			err = runner.Run(tt.setupCtx())
			if tt.wantErr != nil || tt.wantErrContains != "" {
				require.Error(t, err)

				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				}

				if tt.wantErrContains != "" {
					assert.Contains(t, err.Error(), tt.wantErrContains)
				}
			} else {
				require.NoError(t, err)
			}

			client.AssertNumberOfCalls(t, "StopReceivingUpdates", tt.wantStopCalls)
		})
	}
}

func validTelegramUpdate(updateID, messageID int, text string, chatID int64) tgbotapi.Update {
	return tgbotapi.Update{
		UpdateID: updateID,
		Message: &tgbotapi.Message{
			MessageID: messageID,
			Text:      text,
			Chat: &tgbotapi.Chat{
				ID: chatID,
			},
		},
	}
}

func expectedIncomingFromUpdate(update *tgbotapi.Update) telegram.IncomingMessage {
	if update == nil || update.Message == nil || update.Message.Chat == nil {
		return telegram.IncomingMessage{}
	}

	return telegram.IncomingMessage{
		UpdateID: update.UpdateID,
		ChatID:   update.Message.Chat.ID,
		Text:     update.Message.Text,
	}
}
