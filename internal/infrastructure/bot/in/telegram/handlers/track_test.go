package handlers_test

import (
	"context"
	"errors"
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

func TestNewTrackHandler(t *testing.T) {
	t.Parallel()

	start := handlermocks.NewStartTrackUseCase(t)
	ensure := handlermocks.NewEnsureChatRegisteredUseCase(t)
	provide := handlermocks.NewTrackProvideTrackURLUseCase(t)

	_, err := handlers.NewTrackHandler(nil, ensure, provide)
	require.Error(t, err)
	require.ErrorIs(t, err, handlers.ErrStartTrackUseCaseNil)

	_, err = handlers.NewTrackHandler(start, nil, provide)
	require.Error(t, err)
	require.ErrorIs(t, err, handlers.ErrEnsureChatRegisteredUseCaseNil)

	_, err = handlers.NewTrackHandler(start, ensure, nil)
	require.Error(t, err)
	require.ErrorIs(t, err, handlers.ErrTrackProvideTrackURLUseCaseNil)

	h, err := handlers.NewTrackHandler(start, ensure, provide)
	require.NoError(t, err)
	require.NotNil(t, h)
}

func TestTrackHandlerHandle(t *testing.T) {
	t.Parallel()

	t.Run("chat not registered", func(t *testing.T) {
		t.Parallel()

		start := handlermocks.NewStartTrackUseCase(t)
		ensure := handlermocks.NewEnsureChatRegisteredUseCase(t)
		provide := handlermocks.NewTrackProvideTrackURLUseCase(t)

		ensure.EXPECT().
			Handle(mock.Anything, command.EnsureChatRegisteredCommand{ChatID: domain.ChatID(100)}).
			Return(ports.ErrChatNotFound).
			Once()

		h, err := handlers.NewTrackHandler(start, ensure, provide)
		require.NoError(t, err)

		out, err := h.Handle(context.Background(), telegram.IncomingMessage{
			ChatID: 100,
			Text:   "/track",
		})
		require.NoError(t, err)
		assert.Equal(t, int64(100), out.ChatID)
		assert.Contains(t, out.Text, "/start")
	})

	t.Run("ensure fails with unexpected error", func(t *testing.T) {
		t.Parallel()

		wantErr := errors.New("network failed")
		start := handlermocks.NewStartTrackUseCase(t)
		ensure := handlermocks.NewEnsureChatRegisteredUseCase(t)
		provide := handlermocks.NewTrackProvideTrackURLUseCase(t)

		ensure.EXPECT().
			Handle(mock.Anything, command.EnsureChatRegisteredCommand{ChatID: domain.ChatID(100)}).
			Return(wantErr).
			Once()

		h, err := handlers.NewTrackHandler(start, ensure, provide)
		require.NoError(t, err)

		_, err = h.Handle(context.Background(), telegram.IncomingMessage{
			ChatID: 100,
			Text:   "/track",
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("success without inline url", func(t *testing.T) {
		t.Parallel()

		start := handlermocks.NewStartTrackUseCase(t)
		ensure := handlermocks.NewEnsureChatRegisteredUseCase(t)
		provide := handlermocks.NewTrackProvideTrackURLUseCase(t)

		ensure.EXPECT().
			Handle(mock.Anything, command.EnsureChatRegisteredCommand{ChatID: domain.ChatID(100)}).
			Return(nil).
			Once()
		start.EXPECT().
			Handle(mock.Anything, command.StartTrackCommand{ChatID: domain.ChatID(100)}).
			Return(nil).
			Once()

		h, err := handlers.NewTrackHandler(start, ensure, provide)
		require.NoError(t, err)

		out, err := h.Handle(context.Background(), telegram.IncomingMessage{
			ChatID: 100,
			Text:   "/track",
		})
		require.NoError(t, err)
		assert.Equal(t, int64(100), out.ChatID)
		assert.NotEmpty(t, out.Text)
	})

	t.Run("success with inline url", func(t *testing.T) {
		t.Parallel()

		start := handlermocks.NewStartTrackUseCase(t)
		ensure := handlermocks.NewEnsureChatRegisteredUseCase(t)
		provide := handlermocks.NewTrackProvideTrackURLUseCase(t)

		ensure.EXPECT().
			Handle(mock.Anything, command.EnsureChatRegisteredCommand{ChatID: domain.ChatID(100)}).
			Return(nil).
			Once()
		start.EXPECT().
			Handle(mock.Anything, command.StartTrackCommand{ChatID: domain.ChatID(100)}).
			Return(nil).
			Once()
		provide.EXPECT().
			Handle(mock.Anything, command.ProvideTrackURLCommand{
				ChatID: domain.ChatID(100),
				URL:    "https://github.com/user/repo",
			}).
			Return(command.ProvideTrackURLResult{}, nil).
			Once()

		h, err := handlers.NewTrackHandler(start, ensure, provide)
		require.NoError(t, err)

		out, err := h.Handle(context.Background(), telegram.IncomingMessage{
			ChatID: 100,
			Text:   "/track https://github.com/user/repo",
		})
		require.NoError(t, err)
		assert.Equal(t, int64(100), out.ChatID)
		assert.NotEmpty(t, out.Text)
		assert.NotContains(t, out.Text, "/start")
	})

	t.Run("inline url invalid", func(t *testing.T) {
		t.Parallel()

		start := handlermocks.NewStartTrackUseCase(t)
		ensure := handlermocks.NewEnsureChatRegisteredUseCase(t)
		provide := handlermocks.NewTrackProvideTrackURLUseCase(t)

		ensure.EXPECT().
			Handle(mock.Anything, command.EnsureChatRegisteredCommand{ChatID: domain.ChatID(100)}).
			Return(nil).
			Once()
		start.EXPECT().
			Handle(mock.Anything, command.StartTrackCommand{ChatID: domain.ChatID(100)}).
			Return(nil).
			Once()
		provide.EXPECT().
			Handle(mock.Anything, command.ProvideTrackURLCommand{
				ChatID: domain.ChatID(100),
				URL:    "bad-url",
			}).
			Return(command.ProvideTrackURLResult{}, command.ErrTrackURLInvalid).
			Once()

		h, err := handlers.NewTrackHandler(start, ensure, provide)
		require.NoError(t, err)

		out, err := h.Handle(context.Background(), telegram.IncomingMessage{
			ChatID: 100,
			Text:   "/track bad-url",
		})
		require.NoError(t, err)
		assert.Equal(t, int64(100), out.ChatID)
		assert.NotEmpty(t, out.Text)
	})
}
