package command

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

const defaultLinkUpdateDescription = "link updated"

const defaultLinkCheckWorkers = 4

type CheckLinkUpdatesCommand struct {
	Now time.Time
}

type CheckLinkUpdatesResult struct {
	CheckedLinks int
	SentUpdates  int
}

type CheckLinkUpdatesHandler struct {
	repository      ports.Repository
	metadataFetcher ports.LinkMetadataFetcher
	updateSender    ports.LinkUpdateSender
}

type linkProcessResult struct {
	sent bool
	err  error
}

func NewCheckLinkUpdatesHandler(
	repository ports.Repository,
	metadataFetcher ports.LinkMetadataFetcher,
	updateSender ports.LinkUpdateSender,
) (*CheckLinkUpdatesHandler, error) {
	if repository == nil {
		return nil, scrapper.ErrRepositoryNil
	}

	if metadataFetcher == nil {
		return nil, ports.ErrLinkMetadataFetcherNil
	}

	if updateSender == nil {
		return nil, ports.ErrLinkUpdateSenderNil
	}

	return &CheckLinkUpdatesHandler{
		repository:      repository,
		metadataFetcher: metadataFetcher,
		updateSender:    updateSender,
	}, nil
}

func (h *CheckLinkUpdatesHandler) Handle(ctx context.Context, cmd CheckLinkUpdatesCommand) (CheckLinkUpdatesResult, error) {
	now := cmd.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	links, err := h.repository.ListTrackedLinks(ctx)
	if err != nil {
		return CheckLinkUpdatesResult{}, err
	}

	result := CheckLinkUpdatesResult{
		CheckedLinks: len(links),
	}

	workers := linkCheckWorkerCount(len(links))
	if workers == 0 {
		return result, nil
	}

	jobs := make(chan domain.TrackedLink)
	results := make(chan linkProcessResult, len(links))

	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for link := range jobs {
				sent, processErr := h.processLink(ctx, now, &link)
				results <- linkProcessResult{
					sent: sent,
					err:  processErr,
				}
			}
		}()
	}

	for i := range links {
		jobs <- links[i]
	}

	close(jobs)
	wg.Wait()
	close(results)

	var joinedErr error

	for processResult := range results {
		if processResult.sent {
			result.SentUpdates++
		}

		if processResult.err != nil {
			joinedErr = errors.Join(joinedErr, processResult.err)
		}
	}

	return result, joinedErr
}

func (h *CheckLinkUpdatesHandler) processLink(
	ctx context.Context,
	now time.Time,
	link *domain.TrackedLink,
) (bool, error) {
	lastUpdatedAt, err := h.metadataFetcher.FetchLastUpdatedAt(ctx, *link)
	if err != nil {
		updateErr := h.repository.UpdateTrackedLinkCheckState(ctx, link.ID, now, link.LastObservedUpdatedAt)
		if updateErr != nil {
			return false, errors.Join(
				fmt.Errorf("fetch metadata for link_id=%d url=%q: %w", link.ID, link.URL, err),
				fmt.Errorf("update check state for link_id=%d url=%q: %w", link.ID, link.URL, updateErr),
			)
		}

		return false, fmt.Errorf("fetch metadata for link_id=%d url=%q: %w", link.ID, link.URL, err)
	}

	newObservedUpdatedAt := link.LastObservedUpdatedAt
	if newObservedUpdatedAt.IsZero() || lastUpdatedAt.After(newObservedUpdatedAt) {
		newObservedUpdatedAt = lastUpdatedAt.UTC()
	}

	if err = h.repository.UpdateTrackedLinkCheckState(ctx, link.ID, now, newObservedUpdatedAt); err != nil {
		return false, fmt.Errorf("update check state for link_id=%d url=%q: %w", link.ID, link.URL, err)
	}

	if !hasRealUpdate(link.LastObservedUpdatedAt, lastUpdatedAt) {
		return false, nil
	}

	subscriptions, err := h.repository.ListSubscriptionsByLinkID(ctx, link.ID)
	if err != nil {
		return false, fmt.Errorf("list subscriptions for link_id=%d url=%q: %w", link.ID, link.URL, err)
	}

	chatIDs := uniqueChatIDs(subscriptions)
	if len(chatIDs) == 0 {
		return false, nil
	}

	err = h.updateSender.SendLinkUpdate(ctx, ports.LinkUpdate{
		ID:          int64(link.ID),
		URL:         link.URL,
		Description: defaultLinkUpdateDescription,
		ChatIDs:     chatIDs,
	})
	if err != nil {
		return false, fmt.Errorf("send link update for link_id=%d url=%q: %w", link.ID, link.URL, err)
	}

	return true, nil
}

func linkCheckWorkerCount(linksCount int) int {
	if linksCount <= 0 {
		return 0
	}

	if linksCount < defaultLinkCheckWorkers {
		return linksCount
	}

	return defaultLinkCheckWorkers
}

func hasRealUpdate(lastObservedUpdatedAt, currentUpdatedAt time.Time) bool {
	return !lastObservedUpdatedAt.IsZero() && currentUpdatedAt.After(lastObservedUpdatedAt)
}

func uniqueChatIDs(subscriptions []domain.Subscription) []domain.ChatID {
	if len(subscriptions) == 0 {
		return nil
	}

	uniq := make(map[domain.ChatID]struct{}, len(subscriptions))
	for _, subscription := range subscriptions {
		uniq[subscription.ChatID] = struct{}{}
	}

	chatIDs := make([]domain.ChatID, 0, len(uniq))
	for chatID := range uniq {
		chatIDs = append(chatIDs, chatID)
	}

	return chatIDs
}
