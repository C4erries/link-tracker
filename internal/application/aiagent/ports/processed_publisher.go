package ports

import "context"

type Priority string

const (
	PriorityLow    Priority = "LOW"
	PriorityMedium Priority = "MEDIUM"
	PriorityHigh   Priority = "HIGH"
)

type ProcessedUpdate struct {
	LinkID      int64
	Description string
	Title       string
	TgChatIDs   []int64
	Priority    Priority
	Author      string
	CreatedAt   string
	LinkURL     string
	Kind        string
	Source      string
}

type ProcessedUpdatePublisher interface {
	Publish(ctx context.Context, update ProcessedUpdate) error
}
