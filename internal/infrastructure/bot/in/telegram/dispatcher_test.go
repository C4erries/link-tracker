package telegram_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

type staticHandler struct {
	text string
	err  error
}

func (h staticHandler) Handle(_ context.Context, im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	if h.err != nil {
		return telegram.OutgoingMessage{}, h.err
	}

	return telegram.OutgoingMessage{
		ChatID: im.ChatID,
		Text:   h.text,
	}, nil
}

type customOutHandler struct {
	out telegram.OutgoingMessage
	err error
}

func (h customOutHandler) Handle(_ context.Context, _ telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	if h.err != nil {
		return telegram.OutgoingMessage{}, h.err
	}

	return h.out, nil
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newRegistryForDispatcherTests(
	t *testing.T,
	handlers map[telegram.CommandType]telegram.Handler,
	setUnknown bool,
) *telegram.CommandRegistry {
	t.Helper()

	registry := telegram.NewCommandRegistry()

	for commandType, handler := range handlers {
		if commandType == telegram.CommandTypeUnknown {
			continue
		}

		require.NoError(t, registry.Register(commandType, telegram.CommandSpec{Description: commandType.String()}, handler))
	}

	if setUnknown {
		unknownHandler, ok := handlers[telegram.CommandTypeUnknown]
		if ok {
			require.NoError(t, registry.SetUnknownHandler(unknownHandler))
		}
	}

	return registry
}

func TestNewDispatcher(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		logger    *slog.Logger
		registry  *telegram.CommandRegistry
		buildFunc func(*testing.T) *telegram.CommandRegistry
		wantErr   error
	}{
		{
			name:    "nil logger",
			logger:  nil,
			wantErr: telegram.ErrLoggerNil,
			buildFunc: func(t *testing.T) *telegram.CommandRegistry {
				return newRegistryForDispatcherTests(t, map[telegram.CommandType]telegram.Handler{
					telegram.CommandTypeStart: staticHandler{text: "start"},
					telegram.CommandTypeHelp:  staticHandler{text: "help"},
				}, true)
			},
		},
		{
			name:    "nil registry",
			logger:  newTestLogger(),
			wantErr: telegram.ErrCommandRegistryNil,
		},
		{
			name:   "missing unknown handler",
			logger: newTestLogger(),
			buildFunc: func(t *testing.T) *telegram.CommandRegistry {
				return newRegistryForDispatcherTests(t, map[telegram.CommandType]telegram.Handler{
					telegram.CommandTypeStart: staticHandler{text: "start"},
					telegram.CommandTypeHelp:  staticHandler{text: "help"},
				}, false)
			},
			wantErr: telegram.ErrUnknownHandlerNotSet,
		},
		{
			name:   "success",
			logger: newTestLogger(),
			buildFunc: func(t *testing.T) *telegram.CommandRegistry {
				return newRegistryForDispatcherTests(t, map[telegram.CommandType]telegram.Handler{
					telegram.CommandTypeStart:   staticHandler{text: "start"},
					telegram.CommandTypeHelp:    staticHandler{text: "help"},
					telegram.CommandTypeUnknown: staticHandler{text: "unknown"},
				}, true)
			},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry := tt.registry
			if tt.buildFunc != nil {
				registry = tt.buildFunc(t)
			}

			dispatcher, err := telegram.NewDispatcher(tt.logger, registry)
			if tt.wantErr != nil {
				require.Error(t, err)
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, dispatcher)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, dispatcher)
		})
	}
}

func TestDispatcherDispatch(t *testing.T) {
	t.Parallel()

	handlerErr := errors.New("handler failed")

	tests := []struct {
		name     string
		input    telegram.IncomingMessage
		handlers map[telegram.CommandType]telegram.Handler
		wantOut  telegram.OutgoingMessage
		wantErr  error
	}{
		{
			name:  "start command",
			input: telegram.IncomingMessage{ChatID: 1, Text: "/start"},
			handlers: map[telegram.CommandType]telegram.Handler{
				telegram.CommandTypeStart:   staticHandler{text: "start"},
				telegram.CommandTypeHelp:    staticHandler{text: "help"},
				telegram.CommandTypeUnknown: staticHandler{text: "unknown"},
			},
			wantOut: telegram.OutgoingMessage{ChatID: 1, Text: "start"},
		},
		{
			name:  "help command with args",
			input: telegram.IncomingMessage{ChatID: 2, Text: "/help more"},
			handlers: map[telegram.CommandType]telegram.Handler{
				telegram.CommandTypeStart:   staticHandler{text: "start"},
				telegram.CommandTypeHelp:    staticHandler{text: "help"},
				telegram.CommandTypeUnknown: staticHandler{text: "unknown"},
			},
			wantOut: telegram.OutgoingMessage{ChatID: 2, Text: "help"},
		},
		{
			name:  "unknown command",
			input: telegram.IncomingMessage{ChatID: 3, Text: "/unsupported"},
			handlers: map[telegram.CommandType]telegram.Handler{
				telegram.CommandTypeStart:   staticHandler{text: "start"},
				telegram.CommandTypeHelp:    staticHandler{text: "help"},
				telegram.CommandTypeUnknown: staticHandler{text: "unknown"},
			},
			wantOut: telegram.OutgoingMessage{ChatID: 3, Text: "unknown"},
		},
		{
			name:  "handler returns error",
			input: telegram.IncomingMessage{ChatID: 4, Text: "/start"},
			handlers: map[telegram.CommandType]telegram.Handler{
				telegram.CommandTypeStart:   staticHandler{err: handlerErr},
				telegram.CommandTypeHelp:    staticHandler{text: "help"},
				telegram.CommandTypeUnknown: staticHandler{text: "unknown"},
			},
			wantErr: handlerErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry := newRegistryForDispatcherTests(t, tt.handlers, true)
			dispatcher, err := telegram.NewDispatcher(newTestLogger(), registry)
			require.NoError(t, err)

			got, err := dispatcher.Dispatch(context.Background(), tt.input)
			if tt.wantErr != nil {
				require.Error(t, err)
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantOut, got)
		})
	}
}

func TestDispatcherDispatchFixesOutgoingChatID(t *testing.T) {
	t.Parallel()

	registry := newRegistryForDispatcherTests(t, map[telegram.CommandType]telegram.Handler{
		telegram.CommandTypeStart:   customOutHandler{out: telegram.OutgoingMessage{ChatID: 999, Text: "start"}},
		telegram.CommandTypeHelp:    staticHandler{text: "help"},
		telegram.CommandTypeUnknown: staticHandler{text: "unknown"},
	}, true)

	dispatcher, err := telegram.NewDispatcher(newTestLogger(), registry)
	require.NoError(t, err)

	out, err := dispatcher.Dispatch(context.Background(), telegram.IncomingMessage{
		ChatID: 42,
		Text:   "/start",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(42), out.ChatID)
	assert.Equal(t, "start", out.Text)
}
