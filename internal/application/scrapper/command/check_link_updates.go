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

const trackedLinksPageSize int32 = 100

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

	var (
		result    CheckLinkUpdatesResult
		joinedErr error
		offset    int32
	)

	for {
		links, err := h.repository.ListTrackedLinks(ctx, offset, trackedLinksPageSize)
		if err != nil {
			return CheckLinkUpdatesResult{}, fmt.Errorf("list tracked links: %w", err)
		}

		if len(links) == 0 {
			break
		}

		pageSent, pageErr := h.processPage(ctx, now, links)
		result.CheckedLinks += len(links)
		result.SentUpdates += pageSent

		if pageErr != nil {
			joinedErr = errors.Join(joinedErr, pageErr)
		}

		//nolint:gosec // bounded by trackedLinksPageSize.
		if int32(len(links)) < trackedLinksPageSize {
			break
		}

		//nolint:gosec // bounded by trackedLinksPageSize.
		offset += int32(len(links))
	}

	return result, joinedErr
}

func (h *CheckLinkUpdatesHandler) processPage(
	ctx context.Context,
	now time.Time,
	links []domain.TrackedLink,
) (int, error) {
	workers := linkCheckWorkerCount(len(links))
	if workers == 0 {
		return 0, nil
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

	var (
		sentUpdates int
		joinedErr   error
	)

	for processResult := range results {
		if processResult.sent {
			sentUpdates++
		}

		if processResult.err != nil {
			joinedErr = errors.Join(joinedErr, processResult.err)
		}
	}

	return sentUpdates, joinedErr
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

	if !hasRealUpdate(link.LastObservedUpdatedAt, lastUpdatedAt) {
		return false, h.updateCheckState(ctx, link, now, newObservedUpdatedAt)
	}

	subscriptions, err := h.repository.ListSubscriptionsByLinkID(ctx, link.ID)
	if err != nil {
		return false, fmt.Errorf("list subscriptions for link_id=%d url=%q: %w", link.ID, link.URL, err)
	}

	chatIDs := uniqueChatIDs(subscriptions)
	if len(chatIDs) == 0 {
		return false, h.updateCheckState(ctx, link, now, newObservedUpdatedAt)
	}

	err = h.updateSender.SendLinkUpdate(ctx, ports.LinkUpdate{
		ID:          int64(link.ID),
		URL:         link.URL,
		Description: defaultLinkUpdateDescription,
		ChatIDs:     chatIDs,
	})
	if err != nil {
		updateErr := h.updateCheckState(ctx, link, now, link.LastObservedUpdatedAt)
		if updateErr != nil {
			return false, errors.Join(
				fmt.Errorf("send link update for link_id=%d url=%q: %w", link.ID, link.URL, err),
				updateErr,
			)
		}

		return false, fmt.Errorf("send link update for link_id=%d url=%q: %w", link.ID, link.URL, err)
	}

	if updateErr := h.updateCheckState(ctx, link, now, newObservedUpdatedAt); updateErr != nil {
		return false, updateErr
	}

	return true, nil
}

func (h *CheckLinkUpdatesHandler) updateCheckState(
	ctx context.Context,
	link *domain.TrackedLink,
	now time.Time,
	lastObservedUpdatedAt time.Time,
) error {
	if err := h.repository.UpdateTrackedLinkCheckState(ctx, link.ID, now, lastObservedUpdatedAt); err != nil {
		return fmt.Errorf("update check state for link_id=%d url=%q: %w", link.ID, link.URL, err)
	}

	return nil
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
