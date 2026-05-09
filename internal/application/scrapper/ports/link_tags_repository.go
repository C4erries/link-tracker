package ports

import (
	"context"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type LinkTagsRepository interface {
	AddLinkTag(ctx context.Context, chatID domain.ChatID, url string, tag string) error
	RemoveLinkTag(ctx context.Context, chatID domain.ChatID, url string, tag string) error
}
