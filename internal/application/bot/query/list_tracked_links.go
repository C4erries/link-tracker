package query

import (
	"context"
	"errors"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var ErrTrackedLinksQueryGatewayNil = errors.New("tracked links query gateway is nil")

type TrackedLinkListItem struct {
	ID   int64
	URL  string
	Tags []string
}

type ListTrackedLinksResult struct {
	Links []TrackedLinkListItem
	Size  int32
}

type TrackedLinksQueryGateway interface {
	ListTrackedLinks(ctx context.Context, chatID domain.ChatID, tag *string) (ListTrackedLinksResult, error)
}

type ListTrackedLinksHandler struct {
	querier TrackedLinksQueryGateway
}

func NewListTrackedLinksHandler(querier TrackedLinksQueryGateway) (*ListTrackedLinksHandler, error) {
	if querier == nil {
		return nil, ErrTrackedLinksQueryGatewayNil
	}

	return &ListTrackedLinksHandler{querier: querier}, nil
}

func (h *ListTrackedLinksHandler) Handle(ctx context.Context, chatID domain.ChatID, tagPtr *string) (ListTrackedLinksResult, error) {
	result, err := h.querier.ListTrackedLinks(ctx, chatID, tagPtr)
	if err != nil {
		return ListTrackedLinksResult{}, fmt.Errorf("list tracked links: %w", err)
	}

	return result, nil
}
