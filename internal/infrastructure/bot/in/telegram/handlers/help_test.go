package handlers_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/testtools"
)

func TestHelpHandlerHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   telegram.IncomingMessage
	}{
		{
			name: "returns all registered commands",
			in:   telegram.IncomingMessage{ChatID: 100},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry := telegram.NewCommandRegistry()
			require.NoError(t, registry.Register(telegram.CommandTypeStart, telegram.CommandSpec{Description: "start"}, testtools.NoopHandler{}))
			require.NoError(t, registry.Register(telegram.CommandTypeHelp, telegram.CommandSpec{Description: "help"}, testtools.NoopHandler{}))
			require.NoError(t, registry.SetUnknownHandler(testtools.NoopHandler{}))

			h, err := handlers.NewHelpHandler(registry)
			require.NoError(t, err)
			out, err := h.Handle(context.Background(), tt.in)

			require.NoError(t, err)
			assert.Equal(t, tt.in.ChatID, out.ChatID)

			for _, command := range registry.ListCommands() {
				assert.Contains(t, out.Text, command.Type.Sprint())
				assert.Contains(t, out.Text, command.Spec.Description)
			}
		})
	}
}
