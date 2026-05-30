package command

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

const defaultLinkCheckWorkers = 4

type CheckLinkUpdatesCommand struct {
	Now       time.Time
	BatchSize uint64
	Workers   int
}

type FailedLink struct {
	ID     domain.LinkID
	URL    string
	Reason string
}

type CheckLinkUpdatesResult struct {
	CheckedLinks int
	SentUpdates  int
	FailedLinks  []FailedLink
}

type CheckLinkUpdatesHandler struct {
	repository     ports.Repository
	changeObserver ports.LinkChangeObserver
	updateSender   ports.LinkUpdateSender
	transactor     app.Transactor
}

type linkProcessResult struct {
	sentUpdates int
	linkID      domain.LinkID
	linkURL     string
	err         error
}

func NewCheckLinkUpdatesHandler(
	repository ports.Repository,
	changeObserver ports.LinkChangeObserver,
	updateSender ports.LinkUpdateSender,
	transactor app.Transactor,
) (*CheckLinkUpdatesHandler, error) {
	if repository == nil {
		return nil, scrapper.ErrRepositoryNil
	}

	if changeObserver == nil {
		return nil, ports.ErrLinkChangeObserverNil
	}

	if updateSender == nil {
		return nil, ports.ErrLinkUpdateSenderNil
	}

	if transactor == nil {
		return nil, app.ErrTransactorNil
	}

	return &CheckLinkUpdatesHandler{
		repository:     repository,
		changeObserver: changeObserver,
		updateSender:   updateSender,
		transactor:     transactor,
	}, nil
}

func (h *CheckLinkUpdatesHandler) Handle(ctx context.Context, cmd CheckLinkUpdatesCommand) (CheckLinkUpdatesResult, error) {
	startedAt := cmd.Now.UTC()
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}

	totalResult := CheckLinkUpdatesResult{}

	var joinedErr error

	for {
		select {
		case <-ctx.Done():
			return totalResult, errors.Join(joinedErr, ctx.Err())
		default:
			links, err := h.repository.FindTrackedLinksForCheck(ctx, startedAt, cmd.BatchSize)
			if err != nil {
				return totalResult, errors.Join(joinedErr, err)
			}

			if len(links) == 0 {
				return totalResult, joinedErr
			}

			result, err := h.processBatch(ctx, links, startedAt, cmd.Workers)

			totalResult.CheckedLinks += result.CheckedLinks
			totalResult.SentUpdates += result.SentUpdates
			totalResult.FailedLinks = append(totalResult.FailedLinks, result.FailedLinks...)

			joinedErr = errors.Join(joinedErr, err)
		}
	}
}

func (h *CheckLinkUpdatesHandler) processBatch(
	ctx context.Context,
	links []domain.TrackedLink,
	now time.Time,
	workersLimit int,
) (CheckLinkUpdatesResult, error) {
	result := CheckLinkUpdatesResult{}

	var joinedErr error

	workers := linkCheckWorkerCount(len(links), workersLimit)
	if workers == 0 {
		return result, joinedErr
	}

	jobs := make(chan *domain.TrackedLink)
	processResults := make(chan linkProcessResult, len(links))

	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for link := range jobs {
				sentUpdates, processErr := h.processLink(ctx, now, link)
				processResults <- linkProcessResult{
					sentUpdates: sentUpdates,
					linkID:      link.ID,
					linkURL:     link.URL,
					err:         processErr,
				}
			}
		}()
	}

loop:
	for i := range links {
		select {
		case <-ctx.Done():
			joinedErr = errors.Join(joinedErr, ctx.Err())
			break loop
		case jobs <- &links[i]:
		}
	}

	close(jobs)
	wg.Wait()
	close(processResults)

	for processResult := range processResults {
		result.SentUpdates += processResult.sentUpdates

		if processResult.err != nil {
			joinedErr = errors.Join(joinedErr, processResult.err)
			result.FailedLinks = append(result.FailedLinks, FailedLink{
				ID:     processResult.linkID,
				URL:    processResult.linkURL,
				Reason: processResult.err.Error(),
			})
		} else {
			result.CheckedLinks++
		}
	}

	sort.Slice(result.FailedLinks, func(i, j int) bool {
		if result.FailedLinks[i].ID == result.FailedLinks[j].ID {
			return result.FailedLinks[i].URL < result.FailedLinks[j].URL
		}

		return result.FailedLinks[i].ID < result.FailedLinks[j].ID
	})

	return result, joinedErr
}

func (h *CheckLinkUpdatesHandler) processLink(
	ctx context.Context,
	now time.Time,
	link *domain.TrackedLink,
) (int, error) {
	linkObservation, err := h.changeObserver.ObserveChanges(ctx, link)
	if err != nil {
		updateErr := h.repository.UpdateTrackedLinkCheckState(ctx, link.ID, now, link.LastObservedUpdatedAt)
		if updateErr != nil {
			return 0, errors.Join(
				fmt.Errorf("fetch metadata for link_id=%d url=%q: %w", link.ID, link.URL, err),
				fmt.Errorf("update check state for link_id=%d url=%q: %w", link.ID, link.URL, updateErr),
			)
		}

		return 0, fmt.Errorf("fetch metadata for link_id=%d url=%q: %w", link.ID, link.URL, err)
	}

	newObservedUpdatedAt := link.LastObservedUpdatedAt
	if newObservedUpdatedAt.IsZero() || linkObservation.ObservedAt.After(newObservedUpdatedAt) {
		newObservedUpdatedAt = linkObservation.ObservedAt.UTC()
	}

	if !hasRealUpdate(linkObservation) {
		return 0, h.updateCheckState(ctx, link, now, newObservedUpdatedAt)
	}

	subscriptions, err := h.repository.ListSubscriptionsByLinkID(ctx, link.ID)
	if err != nil {
		return 0, fmt.Errorf("list subscriptions for link_id=%d url=%q: %w", link.ID, link.URL, err)
	}

	chatIDs := uniqueChatIDs(subscriptions)
	if len(chatIDs) == 0 {
		return 0, h.updateCheckState(ctx, link, now, newObservedUpdatedAt)
	}

	var sentUpdates int

	if txErr := h.transactor.WithTx(ctx, func(ctx context.Context) error {
		txSentUpdates, sendErr := h.sendLinkUpdates(ctx, link, linkObservation.Changes, chatIDs)
		if sendErr != nil {
			return fmt.Errorf("send link update for link_id=%d url=%q: %w", link.ID, link.URL, sendErr)
		}

		if updateErr := h.updateCheckState(ctx, link, now, newObservedUpdatedAt); updateErr != nil {
			return updateErr
		}

		sentUpdates = txSentUpdates

		return nil
	}); txErr != nil {
		return 0, fmt.Errorf("link update transaction for link_id=%d url=%q: %w", link.ID, link.URL, txErr)
	}

	return sentUpdates, nil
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

func linkCheckWorkerCount(linksCount, configuredWorkers int) int {
	if linksCount <= 0 {
		return 0
	}

	if configuredWorkers <= 0 {
		configuredWorkers = defaultLinkCheckWorkers
	}

	if linksCount < configuredWorkers {
		return linksCount
	}

	return configuredWorkers
}

func hasRealUpdate(linkObservation domain.LinkObservation) bool {
	return len(linkObservation.Changes) > 0
}

func (h *CheckLinkUpdatesHandler) sendLinkUpdates(
	ctx context.Context,
	link *domain.TrackedLink,
	changes []domain.LinkChange,
	chatIDs []domain.ChatID,
) (int, error) {
	sentUpdates := 0

	for i := range changes {
		message := formatLinkUpdateMessage(link, &changes[i])
		if err := h.updateSender.SendLinkUpdate(ctx, ports.LinkUpdate{
			ID:        link.ID,
			LinkURL:   linkChangeURL(link, &changes[i]),
			Message:   message,
			Author:    changes[i].Author,
			Preview:   changes[i].Preview,
			Title:     changes[i].Title,
			CreatedAt: formatLinkUpdateTime(changes[i].CreatedAt),
			Kind:      string(changes[i].Kind),
			Source:    string(link.Source),
			ChatIDs:   chatIDs,
		}); err != nil {
			return sentUpdates, fmt.Errorf("send link update: %w", err)
		}

		sentUpdates++
	}

	return sentUpdates, nil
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
