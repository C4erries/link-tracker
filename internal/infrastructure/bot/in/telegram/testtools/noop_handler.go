package testtools

import (
	"context"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

type NoopHandler struct{}

func (h NoopHandler) Handle(_ context.Context, im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	return telegram.OutgoingMessage{ChatID: im.ChatID}, nil
}
