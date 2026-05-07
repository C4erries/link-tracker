package command

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var (
	ErrLinkUpdateURLRequired     = errors.New("link update url is required")
	ErrLinkUpdateChatIDsRequired = errors.New("link update chat ids are required")
)

type NotifyLinkUpdateCommand struct {
	ID          int64
	URL         string
	Description string
	ChatIDs     []domain.ChatID
}

type NotifyLinkUpdateHandler struct {
	sender ports.NotificationSender
}

func NewNotifyLinkUpdateHandler(sender ports.NotificationSender) (*NotifyLinkUpdateHandler, error) {
	if sender == nil {
		return nil, ports.ErrNotificationSenderNil
	}

	return &NotifyLinkUpdateHandler{sender: sender}, nil
}

func (h *NotifyLinkUpdateHandler) Handle(ctx context.Context, cmd NotifyLinkUpdateCommand) error {
	url := strings.TrimSpace(cmd.URL)
	if url == "" {
		return ErrLinkUpdateURLRequired
	}

	if len(cmd.ChatIDs) == 0 {
		return ErrLinkUpdateChatIDsRequired
	}

	text := formatLinkUpdateNotificationText(url, cmd.Description)

	for _, chatID := range cmd.ChatIDs {
		if err := h.sender.SendNotification(ctx, chatID, text); err != nil {
			return fmt.Errorf("send notification to chat %d: %w", chatID, err)
		}
	}

	return nil
}

func formatLinkUpdateNotificationText(url, description string) string {
	description = strings.TrimSpace(description)
	if description == "" {
		return fmt.Sprintf("Link updated: %s", url)
	}

	return fmt.Sprintf("Link updated: %s\n%s", url, description)
}
