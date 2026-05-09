package memory

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type Repository struct {
	mu           sync.RWMutex
	nextLinkID   domain.LinkID
	chats        map[domain.ChatID]struct{}
	linksByID    map[domain.LinkID]domain.TrackedLink
	linkIDByURL  map[string]domain.LinkID
	subsByChat   map[domain.ChatID]map[domain.LinkID]domain.Subscription
	subsByLinkID map[domain.LinkID]map[domain.ChatID]domain.Subscription
}

func NewRepository() *Repository {
	return &Repository{
		nextLinkID:   1,
		chats:        make(map[domain.ChatID]struct{}),
		linksByID:    make(map[domain.LinkID]domain.TrackedLink),
		linkIDByURL:  make(map[string]domain.LinkID),
		subsByChat:   make(map[domain.ChatID]map[domain.LinkID]domain.Subscription),
		subsByLinkID: make(map[domain.LinkID]map[domain.ChatID]domain.Subscription),
	}
}

func (r *Repository) Close() {
}

func (r *Repository) RegisterChat(_ context.Context, chatID domain.ChatID) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.chats[chatID]; exists {
		return appscrapper.ErrChatAlreadyExists
	}

	r.chats[chatID] = struct{}{}
	r.subsByChat[chatID] = make(map[domain.LinkID]domain.Subscription)

	return nil
}

func (r *Repository) RemoveChat(_ context.Context, chatID domain.ChatID) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.chats[chatID]; !exists {
		return appscrapper.ErrChatNotFound
	}

	subscriptions := r.subsByChat[chatID]
	for linkID := range subscriptions {
		r.removeSubscriptionLocked(chatID, linkID)
	}

	delete(r.chats, chatID)
	delete(r.subsByChat, chatID)

	return nil
}

func (r *Repository) AddLink(
	_ context.Context,
	chatID domain.ChatID,
	linkURL string,
	tags []string,
) (ports.LinkRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.chats[chatID]; !exists {
		return ports.LinkRecord{}, appscrapper.ErrChatNotFound
	}

	subscriptions := r.subsByChat[chatID]
	linkID, trackedLink := r.ensureTrackedLinkLocked(linkURL)

	if _, exists := subscriptions[linkID]; exists {
		return ports.LinkRecord{}, appscrapper.ErrLinkAlreadyExists
	}

	subscription := domain.Subscription{
		ChatID: chatID,
		LinkID: linkID,
		Tags:   slices.Clone(tags),
	}

	subscriptions[linkID] = subscription

	byLink := r.subsByLinkID[linkID]
	if byLink == nil {
		byLink = make(map[domain.ChatID]domain.Subscription)
		r.subsByLinkID[linkID] = byLink
	}

	byLink[chatID] = subscription

	return ports.NewLinkRecord(&trackedLink, subscription), nil
}

func (r *Repository) RemoveLink(_ context.Context, chatID domain.ChatID, linkURL string) (ports.LinkRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.chats[chatID]; !exists {
		return ports.LinkRecord{}, appscrapper.ErrChatNotFound
	}

	linkID, exists := r.linkIDByURL[linkURL]
	if !exists {
		return ports.LinkRecord{}, appscrapper.ErrLinkNotFound
	}

	subscriptions := r.subsByChat[chatID]

	subscription, exists := subscriptions[linkID]
	if !exists {
		return ports.LinkRecord{}, appscrapper.ErrLinkNotFound
	}

	trackedLink := r.linksByID[linkID]
	r.removeSubscriptionLocked(chatID, linkID)

	return ports.NewLinkRecord(&trackedLink, subscription), nil
}

func (r *Repository) ListLinks(
	_ context.Context,
	chatID domain.ChatID,
	offset, limit int32,
) ([]ports.LinkRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if _, exists := r.chats[chatID]; !exists {
		return nil, appscrapper.ErrChatNotFound
	}

	subscriptions := r.subsByChat[chatID]

	records := make([]ports.LinkRecord, 0, len(subscriptions))
	for linkID, subscription := range subscriptions {
		trackedLink, exists := r.linksByID[linkID]
		if !exists {
			continue
		}

		records = append(records, ports.NewLinkRecord(&trackedLink, subscription))
	}

	sort.Slice(records, func(i, j int) bool {
		if records[i].ID == records[j].ID {
			return records[i].URL < records[j].URL
		}

		return records[i].ID < records[j].ID
	})

	return paginateSlice(records, offset, limit), nil
}

func (r *Repository) ListTrackedLinks(_ context.Context, offset, limit int32) ([]domain.TrackedLink, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	links := make([]domain.TrackedLink, 0, len(r.linksByID))
	for _, link := range r.linksByID {
		links = append(links, link)
	}

	sort.Slice(links, func(i, j int) bool {
		if links[i].ID == links[j].ID {
			return links[i].URL < links[j].URL
		}

		return links[i].ID < links[j].ID
	})

	return paginateSlice(links, offset, limit), nil
}

func (r *Repository) FindTrackedLinksForCheck(
	_ context.Context,
	checkedBefore time.Time,
	limit uint64,
) ([]domain.TrackedLink, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if limit == 0 {
		return []domain.TrackedLink{}, nil
	}

	links := make([]domain.TrackedLink, 0, len(r.linksByID))
	for _, link := range r.linksByID {
		if link.LastCheckedAt.IsZero() || link.LastCheckedAt.Before(checkedBefore) {
			links = append(links, link)
		}
	}

	sort.Slice(links, func(i, j int) bool {
		leftZero := links[i].LastCheckedAt.IsZero()
		rightZero := links[j].LastCheckedAt.IsZero()

		switch {
		case leftZero != rightZero:
			return leftZero
		case !leftZero && !rightZero && !links[i].LastCheckedAt.Equal(links[j].LastCheckedAt):
			return links[i].LastCheckedAt.Before(links[j].LastCheckedAt)
		case links[i].ID != links[j].ID:
			return links[i].ID < links[j].ID
		default:
			return links[i].URL < links[j].URL
		}
	})

	result := make([]domain.TrackedLink, 0, len(links))

	var count uint64
	for _, link := range links {
		if count == limit {
			break
		}

		result = append(result, link)
		count++
	}

	return result, nil
}

func (r *Repository) AddLinkTag(_ context.Context, chatID domain.ChatID, linkURL, tag string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	subscription, err := r.getSubscriptionLocked(chatID, linkURL)
	if err != nil {
		return err
	}

	for _, existingTag := range subscription.Tags {
		if existingTag == tag {
			return appscrapper.ErrTagAlreadyExists
		}
	}

	subscription.Tags = append(subscription.Tags, tag)
	r.setSubscriptionLocked(subscription)

	return nil
}

func (r *Repository) RemoveLinkTag(_ context.Context, chatID domain.ChatID, linkURL, tag string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	subscription, err := r.getSubscriptionLocked(chatID, linkURL)
	if err != nil {
		return err
	}

	tagIndex := -1

	for i, existingTag := range subscription.Tags {
		if existingTag == tag {
			tagIndex = i
			break
		}
	}

	if tagIndex == -1 {
		return appscrapper.ErrTagNotFound
	}

	subscription.Tags = append(subscription.Tags[:tagIndex], subscription.Tags[tagIndex+1:]...)
	r.setSubscriptionLocked(subscription)

	return nil
}

func (r *Repository) ListLinkTags(
	_ context.Context,
	chatID domain.ChatID,
	linkURL string,
	offset, limit int32,
) ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	subscription, err := r.getSubscriptionLocked(chatID, linkURL)
	if err != nil {
		return nil, err
	}

	tags := slices.Clone(subscription.Tags)
	sort.Strings(tags)

	return paginateSlice(tags, offset, limit), nil
}

func paginateSlice[T any](items []T, offset, limit int32) []T {
	if offset < 0 {
		offset = 0
	}

	total := int32(len(items)) //nolint:gosec // bounded by repository size.
	if offset >= total {
		return []T{}
	}

	end := total
	if limit > 0 && offset+limit < total {
		end = offset + limit
	}

	return items[offset:end]
}

func (r *Repository) ListSubscriptionsByLinkID(_ context.Context, linkID domain.LinkID) ([]domain.Subscription, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if _, exists := r.linksByID[linkID]; !exists {
		return nil, appscrapper.ErrLinkNotFound
	}

	subscriptionsByChat := r.subsByLinkID[linkID]

	subscriptions := make([]domain.Subscription, 0, len(subscriptionsByChat))
	for _, subscription := range subscriptionsByChat {
		subscriptions = append(subscriptions, cloneSubscription(subscription))
	}

	sort.Slice(subscriptions, func(i, j int) bool {
		return subscriptions[i].ChatID < subscriptions[j].ChatID
	})

	return subscriptions, nil
}

func (r *Repository) UpdateTrackedLinkCheckState(
	_ context.Context,
	linkID domain.LinkID,
	lastCheckedAt time.Time,
	lastObservedUpdatedAt time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	trackedLink, exists := r.linksByID[linkID]
	if !exists {
		return appscrapper.ErrLinkNotFound
	}

	trackedLink.LastCheckedAt = lastCheckedAt
	trackedLink.LastObservedUpdatedAt = lastObservedUpdatedAt
	r.linksByID[linkID] = trackedLink

	return nil
}

func (r *Repository) ensureTrackedLinkLocked(rawURL string) (domain.LinkID, domain.TrackedLink) {
	if linkID, exists := r.linkIDByURL[rawURL]; exists {
		return linkID, r.linksByID[linkID]
	}

	linkID := r.nextLinkID
	r.nextLinkID++

	trackedLink := domain.TrackedLink{
		ID:     linkID,
		URL:    rawURL,
		Source: domain.DetectLinkSource(rawURL),
	}

	r.linksByID[linkID] = trackedLink
	r.linkIDByURL[rawURL] = linkID

	return linkID, trackedLink
}

func (r *Repository) removeSubscriptionLocked(chatID domain.ChatID, linkID domain.LinkID) {
	delete(r.subsByChat[chatID], linkID)

	subscriptionsByChat := r.subsByLinkID[linkID]
	delete(subscriptionsByChat, chatID)

	if len(subscriptionsByChat) > 0 {
		return
	}

	delete(r.subsByLinkID, linkID)

	trackedLink := r.linksByID[linkID]
	delete(r.linksByID, linkID)
	delete(r.linkIDByURL, trackedLink.URL)
}

func (r *Repository) getSubscriptionLocked(
	chatID domain.ChatID,
	linkURL string,
) (domain.Subscription, error) {
	if _, exists := r.chats[chatID]; !exists {
		return domain.Subscription{}, appscrapper.ErrChatNotFound
	}

	linkID, exists := r.linkIDByURL[linkURL]
	if !exists {
		return domain.Subscription{}, appscrapper.ErrLinkNotFound
	}

	subscription, exists := r.subsByChat[chatID][linkID]
	if !exists {
		return domain.Subscription{}, appscrapper.ErrLinkNotFound
	}

	return cloneSubscription(subscription), nil
}

func (r *Repository) setSubscriptionLocked(subscription domain.Subscription) {
	updatedSubscription := cloneSubscription(subscription)

	r.subsByChat[subscription.ChatID][subscription.LinkID] = updatedSubscription
	r.subsByLinkID[subscription.LinkID][subscription.ChatID] = updatedSubscription
}

func cloneSubscription(subscription domain.Subscription) domain.Subscription {
	return domain.Subscription{
		ChatID: subscription.ChatID,
		LinkID: subscription.LinkID,
		Tags:   slices.Clone(subscription.Tags),
	}
}
