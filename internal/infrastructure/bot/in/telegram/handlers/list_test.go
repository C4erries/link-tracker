package handlers_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
	handlermocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers/mocks"
)

func TestListHandler_HandleChatNotFound(t *testing.T) {
	t.Parallel()

	listQuery := handlermocks.NewListTrackedLinksQuery(t)
	listQuery.EXPECT().
		Handle(mock.Anything, domain.ChatID(10), (*string)(nil)).
		Return(query.ListTrackedLinksResult{}, ports.ErrChatNotFound)

	h, err := handlers.NewListHandler(listQuery)
	require.NoError(t, err)

	out, err := h.Handle(context.Background(), telegram.IncomingMessage{
		ChatID: 10,
		Text:   "/list",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(10), out.ChatID)
	assert.Contains(t, out.Text, "/start")
}
