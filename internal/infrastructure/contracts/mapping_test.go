package contracts_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	botcommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

func TestMapLinkID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, int64(42), contracts.MapLinkID(domain.LinkID(42)))
}

func TestToDomainLinkID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, domain.LinkID(42), contracts.ToDomainLinkID(42))
}

func TestMapChatIDs(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []int64{11, 22}, contracts.MapChatIDs([]domain.ChatID{11, 22}))
	assert.Nil(t, contracts.MapChatIDs(nil))
	assert.Nil(t, contracts.MapChatIDs([]domain.ChatID{}))
}

func TestToDomainChatIDs(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []domain.ChatID{11, 22}, contracts.ToDomainChatIDs([]int64{11, 22}))
	assert.Nil(t, contracts.ToDomainChatIDs(nil))
	assert.Nil(t, contracts.ToDomainChatIDs([]int64{}))
}

func TestLinkUpdateToEvent(t *testing.T) {
	t.Parallel()

	got := contracts.LinkUpdateToEvent(ports.LinkUpdate{
		ID:      domain.LinkID(10),
		LinkURL: "https://github.com/user/repo",
		Message: "updated",
		ChatIDs: []domain.ChatID{11, 22},
	})

	assert.Equal(t, contracts.LinkUpdateEvent{
		LinkID:    10,
		LinkURL:   "https://github.com/user/repo",
		Message:   "updated",
		TgChatIDs: []int64{11, 22},
	}, got)
}

func TestEventToNotifyLinkUpdateCommand(t *testing.T) {
	t.Parallel()

	got := contracts.EventToNotifyLinkUpdateCommand(contracts.LinkUpdateEvent{
		LinkID:    10,
		LinkURL:   "https://github.com/user/repo",
		Message:   "updated",
		TgChatIDs: []int64{11, 22},
	})

	assert.Equal(t, botcommand.NotifyLinkUpdateCommand{
		Message: "updated",
		ChatIDs: []domain.ChatID{11, 22},
	}, got)
}

func TestProcessedEventToNotifyLinkUpdateCommand(t *testing.T) {
	t.Parallel()

	t.Run("with metadata formats structured message", func(t *testing.T) {
		t.Parallel()

		got := contracts.ProcessedEventToNotifyLinkUpdateCommand(contracts.ProcessedLinkUpdateEvent{
			LinkID:      10,
			Description: "release v1.2.3",
			Title:       "Fix critical bug",
			TgChatIDs:   []int64{11, 22},
			Priority:    "HIGH",
			Author:      "octocat",
			CreatedAt:   "2026-05-28T10:00:00Z",
			LinkURL:     "https://github.com/user/repo/issues/1",
			Kind:        "issue",
			Source:      "github_repo",
		})

		assert.Equal(t, botcommand.NotifyLinkUpdateCommand{
			Message:  "Источник: GitHub\nТип: Issue\nЗаголовок: Fix critical bug\nДата: 2026-05-28T10:00:00Z\nАвтор: octocat\nКонтент: release v1.2.3\nURL: https://github.com/user/repo/issues/1",
			Priority: "HIGH",
			ChatIDs:  []domain.ChatID{11, 22},
		}, got)
	})

	t.Run("with kind/source only (no author/date/url)", func(t *testing.T) {
		t.Parallel()

		got := contracts.ProcessedEventToNotifyLinkUpdateCommand(contracts.ProcessedLinkUpdateEvent{
			LinkID:      10,
			Description: "new answer posted",
			TgChatIDs:   []int64{1},
			Priority:    "MEDIUM",
			Kind:        "answer",
			Source:      "stackoverflow_question",
		})

		assert.Equal(t, botcommand.NotifyLinkUpdateCommand{
			Message:  "Источник: StackOverflow\nТип: Ответ\nКонтент: new answer posted",
			Priority: "MEDIUM",
			ChatIDs:  []domain.ChatID{1},
		}, got)
	})

	t.Run("without metadata falls back to plain description", func(t *testing.T) {
		t.Parallel()

		got := contracts.ProcessedEventToNotifyLinkUpdateCommand(contracts.ProcessedLinkUpdateEvent{
			LinkID:      10,
			Description: "release v1.2.3",
			TgChatIDs:   []int64{11, 22},
			Priority:    "HIGH",
		})

		assert.Equal(t, botcommand.NotifyLinkUpdateCommand{
			Message:  "release v1.2.3",
			Priority: "HIGH",
			ChatIDs:  []domain.ChatID{11, 22},
		}, got)
	})

	t.Run("title-only renders structured message, not plain fallback", func(t *testing.T) {
		t.Parallel()

		got := contracts.ProcessedEventToNotifyLinkUpdateCommand(contracts.ProcessedLinkUpdateEvent{
			LinkID:      10,
			Description: "some body",
			Title:       "My Issue Title",
			TgChatIDs:   []int64{1},
			Priority:    "MEDIUM",
		})

		assert.Equal(t, botcommand.NotifyLinkUpdateCommand{
			Message:  "Заголовок: My Issue Title\nКонтент: some body",
			Priority: "MEDIUM",
			ChatIDs:  []domain.ChatID{1},
		}, got)
	})

	t.Run("grouped event renders header + body without Контент prefix", func(t *testing.T) {
		t.Parallel()

		got := contracts.ProcessedEventToNotifyLinkUpdateCommand(contracts.ProcessedLinkUpdateEvent{
			LinkID:      10,
			Description: "1. Fix A\n   body A\n   https://github.com/repo/1\n\n2. Fix B\n   body B\n   https://github.com/repo/2",
			Source:      "github_repo",
			Kind:        "issue",
			TgChatIDs:   []int64{1},
			Priority:    "HIGH",
			Count:       2,
		})

		wantMsg := "Источник: GitHub\nТип: Issue\nОбновлений: 2\n\n" +
			"1. Fix A\n   body A\n   https://github.com/repo/1\n\n2. Fix B\n   body B\n   https://github.com/repo/2"

		assert.Equal(t, botcommand.NotifyLinkUpdateCommand{
			Message:  wantMsg,
			Priority: "HIGH",
			ChatIDs:  []domain.ChatID{1},
		}, got)
	})
}
