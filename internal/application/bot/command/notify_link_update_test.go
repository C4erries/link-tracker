package command_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	botcommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func TestNotifyLinkUpdateHandler_Handle(t *testing.T) {
	t.Parallel()

	t.Run("sends message to each chat", func(t *testing.T) {
		t.Parallel()

		sender := portsmocks.NewNotificationSender(t)
		sender.EXPECT().SendNotification(context.Background(), domain.ChatID(1), "hello").Return(nil).Once()
		sender.EXPECT().SendNotification(context.Background(), domain.ChatID(2), "hello").Return(nil).Once()

		handler, err := botcommand.NewNotifyLinkUpdateHandler(sender)
		require.NoError(t, err)

		err = handler.Handle(context.Background(), botcommand.NotifyLinkUpdateCommand{
			Message: "hello",
			ChatIDs: []domain.ChatID{1, 2},
		})
		require.NoError(t, err)
	})

	t.Run("empty message returns validation error", func(t *testing.T) {
		t.Parallel()

		sender := portsmocks.NewNotificationSender(t)
		handler, err := botcommand.NewNotifyLinkUpdateHandler(sender)
		require.NoError(t, err)

		err = handler.Handle(context.Background(), botcommand.NotifyLinkUpdateCommand{
			Message: "   ",
			ChatIDs: []domain.ChatID{1},
		})
		assert.ErrorIs(t, err, botcommand.ErrLinkUpdateMessageRequired)
	})

	t.Run("missing chat ids returns validation error", func(t *testing.T) {
		t.Parallel()

		sender := portsmocks.NewNotificationSender(t)
		handler, err := botcommand.NewNotifyLinkUpdateHandler(sender)
		require.NoError(t, err)

		err = handler.Handle(context.Background(), botcommand.NotifyLinkUpdateCommand{
			Message: "hello",
		})
		assert.ErrorIs(t, err, botcommand.ErrLinkUpdateChatIDsRequired)
	})
}
