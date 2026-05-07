package handlers_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
)

func TestNewStartHandler(t *testing.T) {
	t.Parallel()

	h := handlers.NewStartHandler()
	require.NotNil(t, h)
}

func TestStartHandlerHandle(t *testing.T) {
	t.Parallel()

	h := handlers.NewStartHandler()

	out, err := h.Handle(telegram.IncomingMessage{ChatID: 42})
	require.NoError(t, err)
	assert.Equal(t, int64(42), out.ChatID)
	assert.Contains(t, out.Text, "Привет!")
	assert.Contains(t, out.Text, "/help")
}
