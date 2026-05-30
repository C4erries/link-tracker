package contracts

import (
	"fmt"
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
		Title:       update.Title,
		Author:      update.Author,
		CreatedAt:   update.CreatedAt,
		Kind:        update.Kind,
		Source:      update.Source,
		TgChatIDs:   MapChatIDs(update.ChatIDs),
	}
}

func EventToNotifyLinkUpdateCommand(event LinkUpdateEvent) command.NotifyLinkUpdateCommand {
	return command.NotifyLinkUpdateCommand{
		Message: event.Message,
		ChatIDs: ToDomainChatIDs(event.TgChatIDs),
	}
}

var sourceLabels = map[string]string{
	"github_repo":            "GitHub",
	"stackoverflow_question": "StackOverflow",
}

var kindLabels = map[string]string{
	"issue":        "Issue",
	"pull_request": "Pull Request",
	"answer":       "Ответ",
	"comment":      "Комментарий",
}

func ProcessedEventToNotifyLinkUpdateCommand(event ProcessedLinkUpdateEvent) command.NotifyLinkUpdateCommand {
	return command.NotifyLinkUpdateCommand{
		Message:  formatProcessedMessage(event),
		Priority: event.Priority,
		ChatIDs:  ToDomainChatIDs(event.TgChatIDs),
	}
}

func formatProcessedMessage(event ProcessedLinkUpdateEvent) string {
	if event.Count > 1 {
		return buildGroupedMessage(event)
	}
	if event.Author == "" && event.CreatedAt == "" && event.LinkURL == "" &&
		event.Kind == "" && event.Source == "" && event.Title == "" {
		return event.Description
	}

	return buildStructuredMessage(event)
}

func buildGroupedMessage(event ProcessedLinkUpdateEvent) string {
	const maxParts = 8
	parts := make([]string, 0, maxParts)

	if event.Source != "" {
		parts = append(parts, "Источник: "+labelOrRaw(sourceLabels, event.Source))
	}
	if event.Kind != "" {
		parts = append(parts, "Тип: "+labelOrRaw(kindLabels, event.Kind))
	}
	if event.Title != "" {
		parts = append(parts, "Заголовок: "+event.Title)
	}
	if event.CreatedAt != "" {
		parts = append(parts, "Дата: "+event.CreatedAt)
	}
	if event.Author != "" {
		parts = append(parts, "Автор: "+event.Author)
	}
	if event.LinkURL != "" {
		parts = append(parts, "URL: "+event.LinkURL)
	}
	parts = append(parts, fmt.Sprintf("Обновлений: %d", event.Count))

	return strings.Join(parts, "\n") + "\n\n" + event.Description
}

func buildStructuredMessage(event ProcessedLinkUpdateEvent) string {
	const maxParts = 7
	parts := make([]string, 0, maxParts)

	if event.Source != "" {
		parts = append(parts, "Источник: "+labelOrRaw(sourceLabels, event.Source))
	}
	if event.Kind != "" {
		parts = append(parts, "Тип: "+labelOrRaw(kindLabels, event.Kind))
	}
	if event.Title != "" {
		parts = append(parts, "Заголовок: "+event.Title)
	}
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

	return strings.Join(parts, "\n")
}

func labelOrRaw(labels map[string]string, value string) string {
	if mapped, ok := labels[value]; ok {
		return mapped
	}
	return value
}
