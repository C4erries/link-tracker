package telegram

import (
	"context"
	"errors"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var ErrClientNil = errors.New("telegram client is nil")

type Client interface {
	SendMessage(om OutgoingMessage) error
}

type Notifier struct {
	client Client
}

func NewNotifier(client Client) (*Notifier, error) {
	if client == nil {
		return nil, ErrClientNil
	}

	return &Notifier{client: client}, nil
}

func (n *Notifier) SendNotification(_ context.Context, chatID domain.ChatID, text string) error {
	if err := n.client.SendMessage(OutgoingMessage{
		ChatID: int64(chatID),
		Text:   text,
	}); err != nil {
		return fmt.Errorf("send notification: %w", err)
	}

	return nil
}
