package handlers_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
	handlermocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers/mocks"
)

func TestNewStartHandler(t *testing.T) {
	t.Parallel()

	_, err := handlers.NewStartHandler(nil)
	require.Error(t, err)
	require.ErrorIs(t, err, handlers.ErrRegisterChatUseCaseNil)

	register := handlermocks.NewRegisterChatUseCase(t)
	h, err := handlers.NewStartHandler(register)
	require.NoError(t, err)
	require.NotNil(t, h)
}

func TestStartHandlerHandle(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		register := handlermocks.NewRegisterChatUseCase(t)
		register.EXPECT().
			Handle(mock.Anything, command.RegisterChatCommand{ChatID: domain.ChatID(42)}).
			Return(nil).
			Once()

		h, err := handlers.NewStartHandler(register)
		require.NoError(t, err)

		out, err := h.Handle(context.Background(), telegram.IncomingMessage{ChatID: 42})
		require.NoError(t, err)
		assert.Equal(t, int64(42), out.ChatID)
		assert.Contains(t, out.Text, "/help")
	})

	t.Run("register chat failed", func(t *testing.T) {
		t.Parallel()

		wantErr := errors.New("register failed")
		register := handlermocks.NewRegisterChatUseCase(t)
		register.EXPECT().
			Handle(mock.Anything, command.RegisterChatCommand{ChatID: domain.ChatID(42)}).
			Return(wantErr).
			Once()

		h, err := handlers.NewStartHandler(register)
		require.NoError(t, err)

		_, err = h.Handle(context.Background(), telegram.IncomingMessage{ChatID: 42})
		require.Error(t, err)
		assert.ErrorIs(t, err, wantErr)
	})
}
