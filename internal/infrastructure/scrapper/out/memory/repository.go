package memory

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/slicesx"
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
		Tags:   slicesx.CloneStrings(tags),
	}

	subscriptions[linkID] = subscription

	byLink := r.subsByLinkID[linkID]
	if byLink == nil {
		byLink = make(map[domain.ChatID]domain.Subscription)
		r.subsByLinkID[linkID] = byLink
	}

	byLink[chatID] = subscription

	return makeLinkRecord(&trackedLink, subscription), nil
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

	return makeLinkRecord(&trackedLink, subscription), nil
}

func (r *Repository) ListLinks(_ context.Context, chatID domain.ChatID) ([]ports.LinkRecord, error) {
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

		records = append(records, makeLinkRecord(&trackedLink, subscription))
	}

	sort.Slice(records, func(i, j int) bool {
		if records[i].ID == records[j].ID {
			return records[i].URL < records[j].URL
		}

		return records[i].ID < records[j].ID
	})

	return records, nil
}

func (r *Repository) ListTrackedLinks(_ context.Context) ([]domain.TrackedLink, error) {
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

	return links, nil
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
		Source: detectLinkSource(rawURL),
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

func makeLinkRecord(trackedLink *domain.TrackedLink, subscription domain.Subscription) ports.LinkRecord {
	return ports.LinkRecord{
		ID:                    int64(trackedLink.ID),
		URL:                   trackedLink.URL,
		Source:                trackedLink.Source,
		Tags:                  slicesx.CloneStrings(subscription.Tags),
		LastCheckedAt:         trackedLink.LastCheckedAt,
		LastObservedUpdatedAt: trackedLink.LastObservedUpdatedAt,
	}
}

func cloneSubscription(subscription domain.Subscription) domain.Subscription {
	return domain.Subscription{
		ChatID: subscription.ChatID,
		LinkID: subscription.LinkID,
		Tags:   slicesx.CloneStrings(subscription.Tags),
	}
}

func detectLinkSource(rawURL string) domain.LinkSource {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(rawURL))
	if err != nil {
		return domain.LinkSourceUnknown
	}

	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	segments := pathSegments(parsed.Path)

	switch host {
	case "github.com":
		if len(segments) == 2 {
			return domain.LinkSourceGithubRepo
		}
	case "stackoverflow.com":
		if len(segments) >= 2 && (segments[0] == "questions" || segments[0] == "q") && isDigits(segments[1]) {
			return domain.LinkSourceStackOverflowQuestion
		}
	}

	return domain.LinkSourceUnknown
}

func pathSegments(path string) []string {
	raw := strings.Split(strings.Trim(path, "/"), "/")

	segments := make([]string, 0, len(raw))
	for _, part := range raw {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		segments = append(segments, part)
	}

	return segments
}

func isDigits(value string) bool {
	if value == "" {
		return false
	}

	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}
