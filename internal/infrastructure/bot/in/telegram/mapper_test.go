package telegram_test

import (
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

func TestMapUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		update   tgbotapi.Update
		want     telegram.IncomingMessage
		wantBool bool
	}{
		{
			name:     "nil message",
			update:   tgbotapi.Update{UpdateID: 1, Message: nil},
			wantBool: false,
		},
		{
			name: "nil chat",
			update: tgbotapi.Update{
				UpdateID: 2,
				Message:  &tgbotapi.Message{},
			},
			wantBool: false,
		},
		{
			name: "success",
			update: tgbotapi.Update{
				UpdateID: 3,
				Message: &tgbotapi.Message{
					Text: "/start",
					Chat: &tgbotapi.Chat{ID: 123},
				},
			},
			want: telegram.IncomingMessage{
				ChatID:   123,
				Text:     "/start",
				UpdateID: 3,
			},
			wantBool: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := telegram.MapUpdate(&tt.update)
			assert.Equal(t, tt.wantBool, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
