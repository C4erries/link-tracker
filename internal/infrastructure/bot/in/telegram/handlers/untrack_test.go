package handlers_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
	handlermocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers/mocks"
)

func TestUntrackHandler_HandleChatNotFound(t *testing.T) {
	t.Parallel()

	untrack := handlermocks.NewUntrackUseCase(t)
	untrack.EXPECT().
		Handle(mock.Anything, command.UntrackCommand{
			ChatID: domain.ChatID(11),
			URL:    "https://github.com/a/b",
		}).
		Return(ports.ErrChatNotFound).
		Once()

	h, err := handlers.NewUntrackHandler(untrack)
	require.NoError(t, err)

	out, err := h.Handle(context.Background(), telegram.IncomingMessage{
		ChatID: 11,
		Text:   "/untrack https://github.com/a/b",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(11), out.ChatID)
	assert.Contains(t, out.Text, "/start")
}

func TestUntrackHandler_HandleLinkNotTracked(t *testing.T) {
	t.Parallel()

	untrack := handlermocks.NewUntrackUseCase(t)
	untrack.EXPECT().
		Handle(mock.Anything, command.UntrackCommand{
			ChatID: domain.ChatID(11),
			URL:    "https://github.com/a/b",
		}).
		Return(ports.ErrLinkNotTracked).
		Once()

	h, err := handlers.NewUntrackHandler(untrack)
	require.NoError(t, err)

	out, err := h.Handle(context.Background(), telegram.IncomingMessage{
		ChatID: 11,
		Text:   "/untrack https://github.com/a/b",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(11), out.ChatID)
	assert.NotEmpty(t, out.Text)
}
