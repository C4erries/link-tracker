package ports

import (
	"context"
	"errors"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var ErrNotificationSenderNil = errors.New("notification sender is nil")

type NotificationSender interface {
	SendNotification(ctx context.Context, chatID domain.ChatID, text string) error
}
