package ports

import (
	"context"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/prioritizer"
)

type ProcessedUpdate struct {
	LinkID      int64
	Description string
	Title       string
	TgChatIDs   []int64
	Priority    prioritizer.Priority
	Author      string
	CreatedAt   string
	LinkURL     string
	Kind        string
	Source      string
	Count       int
}

type ProcessedUpdatePublisher interface {
	Publish(ctx context.Context, update ProcessedUpdate) error
}
