package ports

import (
	"context"
	"errors"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var (
	ErrLinkMetadataFetcherNil = errors.New("link metadata fetcher is nil")
	ErrLinkUpdateSenderNil    = errors.New("link update sender is nil")
	ErrLinkResourceNotFound   = errors.New("link resource not found")
	ErrLinkUnsupportedSource  = errors.New("link source is unsupported")
	ErrLinkChangeObserverNil  = errors.New("link change observer is nil")
)

type LinkUpdate struct {
	ID        domain.LinkID
	LinkURL   string
	Message   string
	Author    string
	Preview   string
	Title     string
	CreatedAt string
	Kind      string
	Source    string
	ChatIDs   []domain.ChatID
}

type LinkMetadataFetcher interface {
	FetchLastUpdatedAt(ctx context.Context, link domain.TrackedLink) (time.Time, error)
}

type LinkChangeObserver interface {
	ObserveChanges(ctx context.Context, link *domain.TrackedLink) (domain.LinkObservation, error)
}

type LinkUpdateSender interface {
	SendLinkUpdate(ctx context.Context, update LinkUpdate) error
}
