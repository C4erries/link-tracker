package handlers

import (
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

type UnknownHandler struct{}

func NewUnknownHandler() *UnknownHandler {
	return &UnknownHandler{}
}

func (h *UnknownHandler) Handle(im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	text := "Неизвестная команда.\nИспользуйте /help"
	return telegram.OutgoingMessage{ChatID: im.ChatID, Text: text}, nil
}
