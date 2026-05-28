package contracts

import (
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func MapLinkID(linkID domain.LinkID) int64 {
	return int64(linkID)
}

func ToDomainLinkID(linkID int64) domain.LinkID {
	return domain.LinkID(linkID)
}

func MapChatIDs(chatIDs []domain.ChatID) []int64 {
	if len(chatIDs) == 0 {
		return nil
	}

	mapped := make([]int64, 0, len(chatIDs))
	for _, chatID := range chatIDs {
		mapped = append(mapped, int64(chatID))
	}

	return mapped
}

func ToDomainChatIDs(chatIDs []int64) []domain.ChatID {
	if len(chatIDs) == 0 {
		return nil
	}

	mapped := make([]domain.ChatID, 0, len(chatIDs))
	for _, chatID := range chatIDs {
		mapped = append(mapped, domain.ChatID(chatID))
	}

	return mapped
}

func LinkUpdateToEvent(update ports.LinkUpdate) LinkUpdateEvent {
	// Legacy: author is intentionally omitted
	return LinkUpdateEvent{
		LinkID:    MapLinkID(update.ID),
		LinkURL:   update.LinkURL,
		Message:   update.Message,
		TgChatIDs: MapChatIDs(update.ChatIDs),
	}
}

func LinkUpdateToRawEvent(update ports.LinkUpdate) RawLinkUpdateEvent {
	return RawLinkUpdateEvent{
		LinkID:      MapLinkID(update.ID),
		LinkURL:     update.LinkURL,
		Description: update.Preview,
		Author:      update.Author,
		CreatedAt:   update.CreatedAt,
		TgChatIDs:   MapChatIDs(update.ChatIDs),
	}
}

func EventToNotifyLinkUpdateCommand(event LinkUpdateEvent) command.NotifyLinkUpdateCommand {
	return command.NotifyLinkUpdateCommand{
		Message: event.Message,
		ChatIDs: ToDomainChatIDs(event.TgChatIDs),
	}
}

func ProcessedEventToNotifyLinkUpdateCommand(event ProcessedLinkUpdateEvent) command.NotifyLinkUpdateCommand {
	var msg string
	if event.Author != "" || event.CreatedAt != "" || event.LinkURL != "" {
		parts := make([]string, 0, 4)
		if event.CreatedAt != "" {
			parts = append(parts, "Дата: "+event.CreatedAt)
		}
		if event.Author != "" {
			parts = append(parts, "Автор: "+event.Author)
		}
		parts = append(parts, "Контент: "+event.Description)
		if event.LinkURL != "" {
			parts = append(parts, "URL: "+event.LinkURL)
		}
		msg = strings.Join(parts, "\n")
	} else {
		msg = event.Description
	}
	return command.NotifyLinkUpdateCommand{
		Message: msg,
		ChatIDs: ToDomainChatIDs(event.TgChatIDs),
	}
}
