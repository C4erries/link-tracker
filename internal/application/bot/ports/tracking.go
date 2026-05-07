package ports

import (
	"context"
	"errors"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var (
	ErrTrackRepositoryNil = errors.New("track repository nil")
	ErrScrapperGatewayNil = errors.New("scrapper gateway is nil")
	ErrLinkAlreadyTracked = errors.New("link already tracked")
	ErrLinkNotFound       = errors.New("link not found")
	ErrLinkNotTracked     = errors.New("link not tracked")
	ErrChatNotFound       = errors.New("chat not found")
)

type TrackRepository interface {
	Get(ctx context.Context, chatID domain.ChatID) (domain.TrackSession, error)
	Update(ctx context.Context, chatID domain.ChatID, mutate func(session *domain.TrackSession) error) error
}

type ScrapperGateway interface {
	RegisterChat(ctx context.Context, chatID domain.ChatID) error
	EnsureChatRegistered(ctx context.Context, chatID domain.ChatID) error
	AddLink(ctx context.Context, chatID domain.ChatID, pendingURL string, tags []string) error
	RemoveLink(ctx context.Context, chatID domain.ChatID, url string) error
}
