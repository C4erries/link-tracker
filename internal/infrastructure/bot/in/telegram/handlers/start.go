package handlers

import (
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

type StartHandler struct{}

func NewStartHandler() *StartHandler {
	return &StartHandler{}
}

func (h *StartHandler) Handle(im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	text := "Привет!\nИспользуй /help, чтобы узнать все команды."
	return telegram.OutgoingMessage{ChatID: im.ChatID, Text: text}, nil
}
