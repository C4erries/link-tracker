package ports

import (
	"context"
	"slices"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type LinkRecord struct {
	ID                    int64
	URL                   string
	Source                domain.LinkSource
	Tags                  []string
	LastCheckedAt         time.Time
	LastObservedUpdatedAt time.Time
}

func NewLinkRecord(trackedLink *domain.TrackedLink, subscription domain.Subscription) LinkRecord {
	return LinkRecord{
		ID:                    int64(trackedLink.ID),
		URL:                   trackedLink.URL,
		Source:                trackedLink.Source,
		Tags:                  slices.Clone(subscription.Tags),
		LastCheckedAt:         trackedLink.LastCheckedAt,
		LastObservedUpdatedAt: trackedLink.LastObservedUpdatedAt,
	}
}

type Repository interface {
	RegisterChat(ctx context.Context, chatID domain.ChatID) error
	RemoveChat(ctx context.Context, chatID domain.ChatID) error
	AddLink(ctx context.Context, chatID domain.ChatID, url string, tags []string) (LinkRecord, error)
	RemoveLink(ctx context.Context, chatID domain.ChatID, url string) (LinkRecord, error)
	FindTrackedLinksForCheck(ctx context.Context, checkedBefore time.Time, limit uint64) ([]domain.TrackedLink, error)
	ListLinks(ctx context.Context, chatID domain.ChatID, offset, limit int32) ([]LinkRecord, error)
	ListTrackedLinks(ctx context.Context, offset, limit int32) ([]domain.TrackedLink, error)
	ListSubscriptionsByLinkID(ctx context.Context, linkID domain.LinkID) ([]domain.Subscription, error)
	UpdateTrackedLinkCheckState(
		ctx context.Context,
		linkID domain.LinkID,
		lastCheckedAt time.Time,
		lastObservedUpdatedAt time.Time,
	) error
}
