package ports

import (
	"context"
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

type Repository interface {
	RegisterChat(ctx context.Context, chatID domain.ChatID) error
	RemoveChat(ctx context.Context, chatID domain.ChatID) error
	AddLink(ctx context.Context, chatID domain.ChatID, url string, tags []string) (LinkRecord, error)
	RemoveLink(ctx context.Context, chatID domain.ChatID, url string) (LinkRecord, error)
	ListLinks(ctx context.Context, chatID domain.ChatID) ([]LinkRecord, error)
	ListTrackedLinks(ctx context.Context) ([]domain.TrackedLink, error)
	ListSubscriptionsByLinkID(ctx context.Context, linkID domain.LinkID) ([]domain.Subscription, error)
	UpdateTrackedLinkCheckState(
		ctx context.Context,
		linkID domain.LinkID,
		lastCheckedAt time.Time,
		lastObservedUpdatedAt time.Time,
	) error
}
