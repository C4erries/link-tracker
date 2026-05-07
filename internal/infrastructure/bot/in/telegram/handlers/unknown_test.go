package handlers_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
)

func TestUnknownHandlerHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   telegram.IncomingMessage
	}{
		{
			name: "returns unknown command message",
			in:   telegram.IncomingMessage{ChatID: 77, Text: "/not-supported"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := handlers.NewUnknownHandler()
			out, err := h.Handle(tt.in)

			require.NoError(t, err)
			assert.Equal(t, tt.in.ChatID, out.ChatID)
			assert.Contains(t, out.Text, "Неизвестная команда")
			assert.Contains(t, out.Text, "/help")
		})
	}
}
