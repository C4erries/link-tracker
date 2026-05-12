package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/mocks"
	scrappercommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func TestCheckLinkUpdatesHandler_Handle(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.March, 11, 12, 0, 0, 0, time.UTC)

	t.Run("sends only subscribed chats", func(t *testing.T) {
		t.Parallel()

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
		changeObserver := portsmocks.NewLinkChangeObserver(t)
		updateSender := portsmocks.NewLinkUpdateSender(t)

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(2)).
			Return([]domain.TrackedLink{linkWithUpdate, linkWithoutUpdate}, nil).
			Once()

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(2)).
			Return([]domain.TrackedLink{}, nil).
			Once()

		change := domain.LinkChange{
			Kind:      domain.LinkChangeKindIssue,
			Title:     "new issue",
			Author:    "octocat",
			CreatedAt: now.Add(-30 * time.Minute),
			Preview:   "issue preview",
			URL:       "https://github.com/golang/go/issues/1",
		}

		changeObserver.EXPECT().
			ObserveChanges(mock.Anything, &linkWithUpdate).
			Return(domain.LinkObservation{
				ObservedAt: change.CreatedAt,
				Changes:    []domain.LinkChange{change},
			}, nil).
			Once()

		changeObserver.EXPECT().
			ObserveChanges(mock.Anything, &linkWithoutUpdate).
			Return(domain.LinkObservation{
				ObservedAt: linkWithoutUpdate.LastObservedUpdatedAt,
			}, nil).
			Once()

		repository.EXPECT().
			UpdateTrackedLinkCheckState(mock.Anything, linkWithUpdate.ID, now, change.CreatedAt).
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
				if update.ID != linkWithUpdate.ID {
					return false
				}

				if update.LinkURL != linkWithUpdate.URL {
					return false
				}

				expectedMessage := "New issue\n" +
					"Title: new issue\n" +
					"Author: octocat\n" +
					"Created: 2026-03-11T11:30:00Z\n" +
					"Preview: issue preview\n" +
					"URL: https://github.com/golang/go/issues/1"

				if update.Message != expectedMessage {
					return false
				}

				return len(update.ChatIDs) == 2 &&
					containsChatID(update.ChatIDs, domain.ChatID(11)) &&
					containsChatID(update.ChatIDs, domain.ChatID(22))
			})).
			Return(nil).
			Once()

		handler, err := scrappercommand.NewCheckLinkUpdatesHandler(repository, changeObserver, updateSender, immediateTransactor{})
		require.NoError(t, err)

		result, err := handler.Handle(context.Background(), scrappercommand.CheckLinkUpdatesCommand{
			Now:       now,
			BatchSize: 2,
			Workers:   2,
		})
		require.NoError(t, err)

		assert.Equal(t, 2, result.CheckedLinks)
		assert.Equal(t, 1, result.SentUpdates)
		assert.Empty(t, result.FailedLinks)
	})

	t.Run("sends update and advances observed state in transaction", func(t *testing.T) {
		t.Parallel()

		link := domain.TrackedLink{
			ID:                    30,
			URL:                   "https://github.com/golang/go",
			Source:                domain.LinkSourceGithubRepo,
			LastObservedUpdatedAt: now.Add(-2 * time.Hour),
		}
		change := domain.LinkChange{
			Kind:      domain.LinkChangeKindIssue,
			Title:     "new issue",
			Author:    "octocat",
			CreatedAt: now.Add(-10 * time.Minute),
			Preview:   "issue preview",
			URL:       "https://github.com/golang/go/issues/30",
		}

		repository := portsmocks.NewRepository(t)
		changeObserver := portsmocks.NewLinkChangeObserver(t)
		updateSender := portsmocks.NewLinkUpdateSender(t)
		transactor := appmocks.NewTransactor(t)

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(1)).
			Return([]domain.TrackedLink{link}, nil).
			Once()

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(1)).
			Return([]domain.TrackedLink{}, nil).
			Once()

		changeObserver.EXPECT().
			ObserveChanges(mock.Anything, &link).
			Return(domain.LinkObservation{
				ObservedAt: change.CreatedAt,
				Changes:    []domain.LinkChange{change},
			}, nil).
			Once()

		repository.EXPECT().
			ListSubscriptionsByLinkID(mock.Anything, link.ID).
			Return([]domain.Subscription{{ChatID: 42, LinkID: link.ID}}, nil).
			Once()

		txCtx := context.WithValue(context.Background(), txContextKey{}, true)
		txContext := mock.MatchedBy(func(ctx context.Context) bool {
			return ctx.Value(txContextKey{}) == true
		})

		transactor.EXPECT().
			WithTx(mock.Anything, mock.Anything).
			RunAndReturn(func(_ context.Context, fn func(context.Context) error) error {
				return fn(txCtx)
			}).
			Once()

		updateSender.EXPECT().
			SendLinkUpdate(txContext, mock.Anything).
			Return(nil).
			Once()

		repository.EXPECT().
			UpdateTrackedLinkCheckState(txContext, link.ID, now, change.CreatedAt).
			Return(nil).
			Once()

		handler, err := scrappercommand.NewCheckLinkUpdatesHandler(repository, changeObserver, updateSender, transactor)
		require.NoError(t, err)

		result, err := handler.Handle(context.Background(), scrappercommand.CheckLinkUpdatesCommand{
			Now:       now,
			BatchSize: 1,
			Workers:   1,
		})
		require.NoError(t, err)

		assert.Equal(t, 1, result.CheckedLinks)
		assert.Equal(t, 1, result.SentUpdates)
		assert.Empty(t, result.FailedLinks)
	})

	t.Run("sends each change as a separate notification", func(t *testing.T) {
		t.Parallel()

		link := domain.TrackedLink{
			ID:                    3,
			URL:                   "https://github.com/golang/go",
			Source:                domain.LinkSourceGithubRepo,
			LastObservedUpdatedAt: now.Add(-2 * time.Hour),
		}

		firstChange := domain.LinkChange{
			Kind:      domain.LinkChangeKindIssue,
			Title:     "first issue",
			Author:    "alice",
			CreatedAt: now.Add(-40 * time.Minute),
			Preview:   "first preview",
			URL:       "https://github.com/golang/go/issues/101",
		}
		secondChange := domain.LinkChange{
			Kind:      domain.LinkChangeKindPullRequest,
			Title:     "second pr",
			Author:    "bob",
			CreatedAt: now.Add(-30 * time.Minute),
			Preview:   "second preview",
			URL:       "https://github.com/golang/go/pull/102",
		}

		repository := portsmocks.NewRepository(t)
		changeObserver := portsmocks.NewLinkChangeObserver(t)
		updateSender := portsmocks.NewLinkUpdateSender(t)

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(1)).
			Return([]domain.TrackedLink{link}, nil).
			Once()

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(1)).
			Return([]domain.TrackedLink{}, nil).
			Once()

		changeObserver.EXPECT().
			ObserveChanges(mock.Anything, &link).
			Return(domain.LinkObservation{
				ObservedAt: secondChange.CreatedAt,
				Changes:    []domain.LinkChange{firstChange, secondChange},
			}, nil).
			Once()

		repository.EXPECT().
			ListSubscriptionsByLinkID(mock.Anything, link.ID).
			Return([]domain.Subscription{{ChatID: 11, LinkID: link.ID}}, nil).
			Once()

		updateSender.EXPECT().
			SendLinkUpdate(mock.Anything, mock.MatchedBy(func(update ports.LinkUpdate) bool {
				return update.Message == "New issue\n"+
					"Title: first issue\n"+
					"Author: alice\n"+
					"Created: 2026-03-11T11:20:00Z\n"+
					"Preview: first preview\n"+
					"URL: https://github.com/golang/go/issues/101"
			})).
			Return(nil).
			Once()

		updateSender.EXPECT().
			SendLinkUpdate(mock.Anything, mock.MatchedBy(func(update ports.LinkUpdate) bool {
				return update.Message == "New pull request\n"+
					"Title: second pr\n"+
					"Author: bob\n"+
					"Created: 2026-03-11T11:30:00Z\n"+
					"Preview: second preview\n"+
					"URL: https://github.com/golang/go/pull/102"
			})).
			Return(nil).
			Once()

		repository.EXPECT().
			UpdateTrackedLinkCheckState(mock.Anything, link.ID, now, secondChange.CreatedAt).
			Return(nil).
			Once()

		handler, err := scrappercommand.NewCheckLinkUpdatesHandler(repository, changeObserver, updateSender, immediateTransactor{})
		require.NoError(t, err)

		result, err := handler.Handle(context.Background(), scrappercommand.CheckLinkUpdatesCommand{
			Now:       now,
			BatchSize: 1,
			Workers:   1,
		})
		require.NoError(t, err)

		assert.Equal(t, 1, result.CheckedLinks)
		assert.Equal(t, 2, result.SentUpdates)
		assert.Empty(t, result.FailedLinks)
	})

	t.Run("does not advance observed state on send failure", func(t *testing.T) {
		t.Parallel()

		link := domain.TrackedLink{
			ID:                    10,
			URL:                   "https://github.com/golang/go",
			Source:                domain.LinkSourceGithubRepo,
			LastObservedUpdatedAt: now.Add(-2 * time.Hour),
		}
		newUpdatedAt := now.Add(-30 * time.Minute)

		repository := portsmocks.NewRepository(t)
		changeObserver := portsmocks.NewLinkChangeObserver(t)
		updateSender := portsmocks.NewLinkUpdateSender(t)

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(1)).
			Return([]domain.TrackedLink{link}, nil).
			Once()

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(1)).
			Return([]domain.TrackedLink{}, nil).
			Once()

		change := domain.LinkChange{
			Kind:      domain.LinkChangeKindPullRequest,
			Title:     "new pr",
			Author:    "gopher",
			CreatedAt: newUpdatedAt,
			Preview:   "pr preview",
			URL:       "https://github.com/golang/go/pull/1",
		}

		changeObserver.EXPECT().
			ObserveChanges(mock.Anything, &link).
			Return(domain.LinkObservation{
				ObservedAt: newUpdatedAt,
				Changes:    []domain.LinkChange{change},
			}, nil).
			Once()

		repository.EXPECT().
			ListSubscriptionsByLinkID(mock.Anything, link.ID).
			Return([]domain.Subscription{{ChatID: 11, LinkID: link.ID}}, nil).
			Once()

		updateSender.EXPECT().
			SendLinkUpdate(mock.Anything, mock.Anything).
			Return(assert.AnError).
			Once()

		handler, err := scrappercommand.NewCheckLinkUpdatesHandler(repository, changeObserver, updateSender, immediateTransactor{})
		require.NoError(t, err)

		result, err := handler.Handle(context.Background(), scrappercommand.CheckLinkUpdatesCommand{
			Now:       now,
			BatchSize: 1,
			Workers:   1,
		})
		require.Error(t, err)
		require.ErrorContains(t, err, "send link update")
		assert.Equal(t, 0, result.CheckedLinks)
		assert.Equal(t, 0, result.SentUpdates)
		require.Len(t, result.FailedLinks, 1)
		assert.Equal(t, link.ID, result.FailedLinks[0].ID)
		assert.Equal(t, link.URL, result.FailedLinks[0].URL)
	})

	t.Run("processes all due links across batches", func(t *testing.T) {
		t.Parallel()

		firstLink := domain.TrackedLink{
			ID:                    1,
			URL:                   "https://github.com/golang/go",
			Source:                domain.LinkSourceGithubRepo,
			LastObservedUpdatedAt: now.Add(-2 * time.Hour),
		}

		secondLink := domain.TrackedLink{
			ID:                    2,
			URL:                   "https://stackoverflow.com/questions/1",
			Source:                domain.LinkSourceStackOverflowQuestion,
			LastObservedUpdatedAt: now.Add(-3 * time.Hour),
		}

		repository := portsmocks.NewRepository(t)
		changeObserver := portsmocks.NewLinkChangeObserver(t)
		updateSender := portsmocks.NewLinkUpdateSender(t)

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(1)).
			Return([]domain.TrackedLink{firstLink}, nil).
			Once()

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(1)).
			Return([]domain.TrackedLink{secondLink}, nil).
			Once()

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(1)).
			Return([]domain.TrackedLink{}, nil).
			Once()

		changeObserver.EXPECT().
			ObserveChanges(mock.Anything, &firstLink).
			Return(domain.LinkObservation{
				ObservedAt: firstLink.LastObservedUpdatedAt,
			}, nil).
			Once()

		changeObserver.EXPECT().
			ObserveChanges(mock.Anything, &secondLink).
			Return(domain.LinkObservation{
				ObservedAt: secondLink.LastObservedUpdatedAt,
			}, nil).
			Once()

		repository.EXPECT().
			UpdateTrackedLinkCheckState(mock.Anything, firstLink.ID, now, firstLink.LastObservedUpdatedAt).
			Return(nil).
			Once()

		repository.EXPECT().
			UpdateTrackedLinkCheckState(mock.Anything, secondLink.ID, now, secondLink.LastObservedUpdatedAt).
			Return(nil).
			Once()

		handler, err := scrappercommand.NewCheckLinkUpdatesHandler(repository, changeObserver, updateSender, immediateTransactor{})
		require.NoError(t, err)

		result, err := handler.Handle(context.Background(), scrappercommand.CheckLinkUpdatesCommand{
			Now:       now,
			BatchSize: 1,
			Workers:   1,
		})
		require.NoError(t, err)

		assert.Equal(t, 2, result.CheckedLinks)
		assert.Equal(t, 0, result.SentUpdates)
		assert.Empty(t, result.FailedLinks)
	})

	t.Run("continues processing other links when one link fails", func(t *testing.T) {
		t.Parallel()

		failedLink := domain.TrackedLink{
			ID:                    21,
			URL:                   "https://github.com/golang/go",
			Source:                domain.LinkSourceGithubRepo,
			LastObservedUpdatedAt: now.Add(-2 * time.Hour),
		}

		successfulLink := domain.TrackedLink{
			ID:                    22,
			URL:                   "https://stackoverflow.com/questions/1",
			Source:                domain.LinkSourceStackOverflowQuestion,
			LastObservedUpdatedAt: now.Add(-3 * time.Hour),
		}

		repository := portsmocks.NewRepository(t)
		changeObserver := portsmocks.NewLinkChangeObserver(t)
		updateSender := portsmocks.NewLinkUpdateSender(t)

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(2)).
			Return([]domain.TrackedLink{failedLink, successfulLink}, nil).
			Once()

		repository.EXPECT().
			FindTrackedLinksForCheck(mock.Anything, now, uint64(2)).
			Return([]domain.TrackedLink{}, nil).
			Once()

		changeObserver.EXPECT().
			ObserveChanges(mock.Anything, &failedLink).
			Return(domain.LinkObservation{}, assert.AnError).
			Once()

		repository.EXPECT().
			UpdateTrackedLinkCheckState(mock.Anything, failedLink.ID, now, failedLink.LastObservedUpdatedAt).
			Return(nil).
			Once()

		successfulChange := domain.LinkChange{
			Kind:      domain.LinkChangeKindComment,
			Title:     "Question title",
			Author:    "bob",
			CreatedAt: now.Add(-20 * time.Minute),
			Preview:   "comment preview",
			URL:       "https://stackoverflow.com/questions/1#comment-1",
		}

		changeObserver.EXPECT().
			ObserveChanges(mock.Anything, &successfulLink).
			Return(domain.LinkObservation{
				ObservedAt: successfulChange.CreatedAt,
				Changes:    []domain.LinkChange{successfulChange},
			}, nil).
			Once()

		repository.EXPECT().
			ListSubscriptionsByLinkID(mock.Anything, successfulLink.ID).
			Return([]domain.Subscription{{ChatID: 42, LinkID: successfulLink.ID}}, nil).
			Once()

		updateSender.EXPECT().
			SendLinkUpdate(mock.Anything, mock.MatchedBy(func(update ports.LinkUpdate) bool {
				return update.ID == successfulLink.ID &&
					update.LinkURL == successfulLink.URL &&
					update.Message == "New comment\n"+
						"Title: Question title\n"+
						"Author: bob\n"+
						"Created: 2026-03-11T11:40:00Z\n"+
						"Preview: comment preview\n"+
						"URL: https://stackoverflow.com/questions/1#comment-1" &&
					len(update.ChatIDs) == 1 &&
					update.ChatIDs[0] == 42
			})).
			Return(nil).
			Once()

		repository.EXPECT().
			UpdateTrackedLinkCheckState(mock.Anything, successfulLink.ID, now, successfulChange.CreatedAt).
			Return(nil).
			Once()

		handler, err := scrappercommand.NewCheckLinkUpdatesHandler(repository, changeObserver, updateSender, immediateTransactor{})
		require.NoError(t, err)

		result, err := handler.Handle(context.Background(), scrappercommand.CheckLinkUpdatesCommand{
			Now:       now,
			BatchSize: 2,
			Workers:   2,
		})
		require.Error(t, err)
		require.ErrorContains(t, err, "fetch metadata")
		assert.Equal(t, 1, result.CheckedLinks)
		assert.Equal(t, 1, result.SentUpdates)
		require.Len(t, result.FailedLinks, 1)
		assert.Equal(t, failedLink.ID, result.FailedLinks[0].ID)
		assert.Equal(t, failedLink.URL, result.FailedLinks[0].URL)
	})
}

func containsChatID(chatIDs []domain.ChatID, target domain.ChatID) bool {
	for _, chatID := range chatIDs {
		if chatID == target {
			return true
		}
	}

	return false
}

type immediateTransactor struct{}

func (immediateTransactor) WithTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type txContextKey struct{}
