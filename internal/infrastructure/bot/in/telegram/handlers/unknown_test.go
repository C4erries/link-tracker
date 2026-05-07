package handlers_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
	handlermocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers/mocks"
)

func TestUnknownHandlerHandle(t *testing.T) {
	t.Parallel()

	processTrackInput := handlermocks.NewProcessTrackInputUseCase(t)
	h, err := handlers.NewUnknownHandler(processTrackInput)
	require.NoError(t, err)

	out, err := h.Handle(context.Background(), telegram.IncomingMessage{
		ChatID: 77,
		Text:   "/not-supported",
	})

	require.NoError(t, err)
	assert.Equal(t, int64(77), out.ChatID)
	assert.Contains(t, out.Text, "/help")
}

func TestUnknownHandlerHandle_StatusMapping(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		status     command.ProcessTrackInputStatus
		wantSubstr string
	}{
		{
			name:       "awaiting tags",
			status:     command.ProcessTrackInputStatusAwaitingTags,
			wantSubstr: "Ссылка принята",
		},
		{
			name:       "completed",
			status:     command.ProcessTrackInputStatusCompleted,
			wantSubstr: "Отслеживание ссылки включено",
		},
		{
			name:       "no active flow",
			status:     command.ProcessTrackInputStatusNoActiveFlow,
			wantSubstr: "Неизвестная команда",
		},
		{
			name:       "url invalid",
			status:     command.ProcessTrackInputStatusURLInvalid,
			wantSubstr: "Некорректная ссылка",
		},
		{
			name:       "tags invalid",
			status:     command.ProcessTrackInputStatusTagsInvalid,
			wantSubstr: "Некорректный формат тегов",
		},
		{
			name:       "duplicate link",
			status:     command.ProcessTrackInputStatusDuplicateLink,
			wantSubstr: "Ссылка уже отслеживается",
		},
		{
			name:       "chat not registered",
			status:     command.ProcessTrackInputStatusChatNotRegistered,
			wantSubstr: "/start",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			processTrackInput := handlermocks.NewProcessTrackInputUseCase(t)
			processTrackInput.EXPECT().
				Handle(mock.Anything, mock.AnythingOfType("command.ProcessTrackInputCommand")).
				Return(command.ProcessTrackInputResult{Status: tt.status}, nil).
				Once()

			h, err := handlers.NewUnknownHandler(processTrackInput)
			require.NoError(t, err)

			out, err := h.Handle(context.Background(), telegram.IncomingMessage{
				ChatID: 77,
				Text:   "work,study",
			})
			require.NoError(t, err)
			assert.Equal(t, int64(77), out.ChatID)
			assert.Contains(t, out.Text, tt.wantSubstr)
		})
	}
}

func TestUnknownHandlerHandle_UseCaseError(t *testing.T) {
	t.Parallel()

	processTrackInput := handlermocks.NewProcessTrackInputUseCase(t)
	processTrackInput.EXPECT().
		Handle(mock.Anything, mock.AnythingOfType("command.ProcessTrackInputCommand")).
		Return(command.ProcessTrackInputResult{}, assert.AnError).
		Once()

	h, err := handlers.NewUnknownHandler(processTrackInput)
	require.NoError(t, err)

	_, err = h.Handle(context.Background(), telegram.IncomingMessage{
		ChatID: 77,
		Text:   "work,study",
	})
	require.Error(t, err)
}
