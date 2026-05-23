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

	got := contracts.ProcessedEventToNotifyLinkUpdateCommand(contracts.ProcessedLinkUpdateEvent{
		LinkID:      10,
		Description: "release v1.2.3",
		TgChatIDs:   []int64{11, 22},
		Priority:    "HIGH",
	})

	assert.Equal(t, botcommand.NotifyLinkUpdateCommand{
		Message: "release v1.2.3",
		ChatIDs: []domain.ChatID{11, 22},
	}, got)
}
