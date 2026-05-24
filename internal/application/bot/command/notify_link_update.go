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
	ErrLinkUpdateMessageRequired = errors.New("link update message is required")
	ErrLinkUpdateChatIDsRequired = errors.New("link update chat ids are required")
)

type NotifyLinkUpdateCommand struct {
	Message  string
	Priority string // LOW | MEDIUM | HIGH | ""
	ChatIDs  []domain.ChatID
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
	message := strings.TrimSpace(cmd.Message)
	if message == "" {
		return ErrLinkUpdateMessageRequired
	}

	if len(cmd.ChatIDs) == 0 {
		return ErrLinkUpdateChatIDsRequired
	}

	formatted := formatMessage(message, cmd.Priority)
	for _, chatID := range cmd.ChatIDs {
		if err := h.sender.SendNotification(ctx, chatID, formatted); err != nil {
			return fmt.Errorf("send notification to chat %d: %w", chatID, err)
		}
	}

	return nil
}

func formatMessage(msg, priority string) string {
	switch priority {
	case "HIGH":
		return "🔴 " + msg
	case "MEDIUM":
		return "🟡 " + msg
	case "LOW":
		return "🟢 " + msg
	default:
		return msg
	}
}
