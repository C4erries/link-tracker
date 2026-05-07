package telegram_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/testtools"
)

func TestCommandTypeSprint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   telegram.CommandType
		want string
	}{
		{name: "start", in: telegram.CommandTypeStart, want: "/start"},
		{name: "help", in: telegram.CommandTypeHelp, want: "/help"},
		{name: "unknown", in: telegram.CommandTypeUnknown, want: "/unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.in.Sprint())
		})
	}
}

func TestCommandRegistryRegisterAndResolve(t *testing.T) {
	t.Parallel()

	registry := telegram.NewCommandRegistry()
	require.NoError(t, registry.Register(telegram.CommandTypeStart, telegram.CommandSpec{Description: "start"}, testtools.NoopHandler{}))
	require.NoError(t, registry.Register(telegram.CommandTypeHelp, telegram.CommandSpec{Description: "help"}, testtools.NoopHandler{}))
	require.NoError(t, registry.SetUnknownHandler(testtools.NoopHandler{}))

	tests := []struct {
		name  string
		token string
		want  telegram.CommandType
	}{
		{name: "start token", token: "start", want: telegram.CommandTypeStart},
		{name: "help token", token: "help", want: telegram.CommandTypeHelp},
		{name: "unknown token", token: "track", want: telegram.CommandTypeUnknown},
		{name: "empty token", token: "", want: telegram.CommandTypeUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, registry.Resolve(tt.token))
		})
	}
}

func TestCommandRegistryOrder(t *testing.T) {
	t.Parallel()

	registry := telegram.NewCommandRegistry()
	require.NoError(t, registry.Register(telegram.CommandTypeStart, telegram.CommandSpec{Description: "start"}, testtools.NoopHandler{}))
	require.NoError(t, registry.Register(telegram.CommandTypeHelp, telegram.CommandSpec{Description: "help"}, testtools.NoopHandler{}))

	commands := registry.ListCommands()
	require.Len(t, commands, 2)
	assert.Equal(t, telegram.CommandTypeStart, commands[0].Type)
	assert.Equal(t, telegram.CommandTypeHelp, commands[1].Type)
}

func TestCommandRegistryValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(*testing.T) *telegram.CommandRegistry
		wantErr error
	}{
		{
			name: "empty registry",
			setup: func(t *testing.T) *telegram.CommandRegistry {
				t.Helper()
				return telegram.NewCommandRegistry()
			},
			wantErr: telegram.ErrCommandRegistryEmpty,
		},
		{
			name: "unknown handler is required",
			setup: func(t *testing.T) *telegram.CommandRegistry {
				t.Helper()

				registry := telegram.NewCommandRegistry()
				require.NoError(t, registry.Register(telegram.CommandTypeStart, telegram.CommandSpec{Description: "start"}, testtools.NoopHandler{}))

				return registry
			},
			wantErr: telegram.ErrUnknownHandlerNotSet,
		},
		{
			name: "success",
			setup: func(t *testing.T) *telegram.CommandRegistry {
				t.Helper()

				registry := telegram.NewCommandRegistry()
				require.NoError(t, registry.Register(telegram.CommandTypeStart, telegram.CommandSpec{Description: "start"}, testtools.NoopHandler{}))
				require.NoError(t, registry.Register(telegram.CommandTypeHelp, telegram.CommandSpec{Description: "help"}, testtools.NoopHandler{}))
				require.NoError(t, registry.SetUnknownHandler(testtools.NoopHandler{}))

				return registry
			},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry := tt.setup(t)

			err := registry.Validate()
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
		})
	}
}
