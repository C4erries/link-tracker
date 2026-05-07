package telegram

import (
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func MapUpdate(update *tgbotapi.Update) (IncomingMessage, bool) {
	if update == nil {
		return IncomingMessage{}, false
	}

	if update.Message == nil {
		return IncomingMessage{}, false
	}

	if update.Message.Chat == nil {
		return IncomingMessage{}, false
	}

	text := update.Message.Text

	return IncomingMessage{
		ChatID:   update.Message.Chat.ID,
		Text:     text,
		UpdateID: update.UpdateID,
	}, true
}
