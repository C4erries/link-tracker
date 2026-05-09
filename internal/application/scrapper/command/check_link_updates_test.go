package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	scrappercommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func TestCheckLinkUpdatesSendsOnlySubscribedChats(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.March, 11, 12, 0, 0, 0, time.UTC)

	linkWithUpdate := domain.TrackedLink{
		ID:                    1,
		URL:                   "https://github.com/golang/go",
		Source:                domain.LinkSourceGithubRepo,
		LastObservedUpdatedAt: now.Add(-2 * time.Hour),
	}

	linkWithoutUpdate := domain.TrackedLink{
		ID:                    2,
		URL:                   "https://stackoverflow.com/questions/1",
		Source:                domain.LinkSourceStackOverflowQuestion,
		LastObservedUpdatedAt: now.Add(-1 * time.Hour),
	}

	repository := portsmocks.NewRepository(t)
	metadataFetcher := portsmocks.NewLinkMetadataFetcher(t)
	updateSender := portsmocks.NewLinkUpdateSender(t)

	repository.EXPECT().
		ListTrackedLinks(mock.Anything, int32(0), int32(100)).
		Return([]domain.TrackedLink{linkWithUpdate, linkWithoutUpdate}, nil).
		Once()

	metadataFetcher.EXPECT().
		FetchLastUpdatedAt(mock.Anything, linkWithUpdate).
		Return(now.Add(-30*time.Minute), nil).
		Once()

	metadataFetcher.EXPECT().
		FetchLastUpdatedAt(mock.Anything, linkWithoutUpdate).
		Return(now.Add(-1*time.Hour), nil).
		Once()

	repository.EXPECT().
		UpdateTrackedLinkCheckState(mock.Anything, linkWithUpdate.ID, now, now.Add(-30*time.Minute)).
		Return(nil).
		Once()

	repository.EXPECT().
		UpdateTrackedLinkCheckState(mock.Anything, linkWithoutUpdate.ID, now, linkWithoutUpdate.LastObservedUpdatedAt).
		Return(nil).
		Once()

	repository.EXPECT().
		ListSubscriptionsByLinkID(mock.Anything, linkWithUpdate.ID).
		Return([]domain.Subscription{
			{ChatID: 11, LinkID: linkWithUpdate.ID},
			{ChatID: 22, LinkID: linkWithUpdate.ID},
			{ChatID: 11, LinkID: linkWithUpdate.ID},
		}, nil).
		Once()

	updateSender.EXPECT().
		SendLinkUpdate(mock.Anything, mock.MatchedBy(func(update ports.LinkUpdate) bool {
			if update.ID != int64(linkWithUpdate.ID) {
				return false
			}

			if update.URL != linkWithUpdate.URL {
				return false
			}

			return len(update.ChatIDs) == 2 &&
				containsChatID(update.ChatIDs, domain.ChatID(11)) &&
				containsChatID(update.ChatIDs, domain.ChatID(22))
		})).
		Return(nil).
		Once()

	handler, err := scrappercommand.NewCheckLinkUpdatesHandler(repository, metadataFetcher, updateSender)
	require.NoError(t, err)

	result, err := handler.Handle(context.Background(), scrappercommand.CheckLinkUpdatesCommand{Now: now})
	require.NoError(t, err)

	assert.Equal(t, 2, result.CheckedLinks)
	assert.Equal(t, 1, result.SentUpdates)
}

func TestCheckLinkUpdatesDoesNotAdvanceObservedStateOnSendFailure(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.March, 11, 12, 0, 0, 0, time.UTC)
	link := domain.TrackedLink{
		ID:                    10,
		URL:                   "https://github.com/golang/go",
		Source:                domain.LinkSourceGithubRepo,
		LastObservedUpdatedAt: now.Add(-2 * time.Hour),
	}
	newUpdatedAt := now.Add(-30 * time.Minute)

	repository := portsmocks.NewRepository(t)
	metadataFetcher := portsmocks.NewLinkMetadataFetcher(t)
	updateSender := portsmocks.NewLinkUpdateSender(t)

	repository.EXPECT().
		ListTrackedLinks(mock.Anything, int32(0), int32(100)).
		Return([]domain.TrackedLink{link}, nil).
		Once()

	metadataFetcher.EXPECT().
		FetchLastUpdatedAt(mock.Anything, link).
		Return(newUpdatedAt, nil).
		Once()

	repository.EXPECT().
		ListSubscriptionsByLinkID(mock.Anything, link.ID).
		Return([]domain.Subscription{{ChatID: 11, LinkID: link.ID}}, nil).
		Once()

	updateSender.EXPECT().
		SendLinkUpdate(mock.Anything, mock.Anything).
		Return(assert.AnError).
		Once()

	repository.EXPECT().
		UpdateTrackedLinkCheckState(mock.Anything, link.ID, now, link.LastObservedUpdatedAt).
		Return(nil).
		Once()

	handler, err := scrappercommand.NewCheckLinkUpdatesHandler(repository, metadataFetcher, updateSender)
	require.NoError(t, err)

	result, err := handler.Handle(context.Background(), scrappercommand.CheckLinkUpdatesCommand{Now: now})
	require.Error(t, err)
	require.ErrorContains(t, err, "send link update")
	assert.Equal(t, 1, result.CheckedLinks)
	assert.Equal(t, 0, result.SentUpdates)
}

func containsChatID(chatIDs []domain.ChatID, target domain.ChatID) bool {
	for _, chatID := range chatIDs {
		if chatID == target {
			return true
		}
	}

	return false
}
