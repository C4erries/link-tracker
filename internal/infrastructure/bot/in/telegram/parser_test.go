package telegram_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/testtools"
)

func TestParse(t *testing.T) {
	t.Parallel()

	registry := telegram.NewCommandRegistry()
	require.NoError(t, registry.Register(telegram.CommandTypeStart, telegram.CommandSpec{Description: "start"}, testtools.NoopHandler{}))
	require.NoError(t, registry.Register(telegram.CommandTypeHelp, telegram.CommandSpec{Description: "help"}, testtools.NoopHandler{}))
	require.NoError(t, registry.SetUnknownHandler(testtools.NoopHandler{}))

	tests := []struct {
		name string
		in   string
		want telegram.CommandType
	}{
		{
			name: "start command",
			in:   "/start",
			want: telegram.CommandTypeStart,
		},
		{
			name: "help command with args",
			in:   "/help please",
			want: telegram.CommandTypeHelp,
		},
		{
			name: "trimmed command",
			in:   "   /help   ",
			want: telegram.CommandTypeHelp,
		},
		{
			name: "plain text is unknown",
			in:   "hello",
			want: telegram.CommandTypeUnknown,
		},
		{
			name: "empty text is unknown",
			in:   "",
			want: telegram.CommandTypeUnknown,
		},
		{
			name: "unknown command",
			in:   "/some-command",
			want: telegram.CommandTypeUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, telegram.Parse(tt.in, registry))
		})
	}
}
