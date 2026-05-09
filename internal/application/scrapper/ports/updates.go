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
)

type LinkUpdate struct {
	ID          int64
	URL         string
	Description string
	ChatIDs     []domain.ChatID
}

type LinkMetadataFetcher interface {
	FetchLastUpdatedAt(ctx context.Context, link domain.TrackedLink) (time.Time, error)
}

type LinkUpdateSender interface {
	SendLinkUpdate(ctx context.Context, update LinkUpdate) error
}
