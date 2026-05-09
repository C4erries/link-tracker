package query

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/slicesx"
)

var ErrLinkTagsQuerierNil = errors.New("link tags querier is nil")

type ListLinkTagsQuery struct {
	ChatID domain.ChatID
	URL    string
	Offset int32
	Limit  int32
}

type ListLinkTagsResult struct {
	Tags []string
}

type LinkTagsQuerier interface {
	ListLinkTags(ctx context.Context, chatID domain.ChatID, url string, offset, limit int32) ([]string, error)
}

type ListLinkTagsHandler struct {
	querier LinkTagsQuerier
}

func NewListLinkTagsHandler(querier LinkTagsQuerier) (*ListLinkTagsHandler, error) {
	if querier == nil {
		return nil, ErrLinkTagsQuerierNil
	}

	return &ListLinkTagsHandler{querier: querier}, nil
}

func (h *ListLinkTagsHandler) Handle(ctx context.Context, query ListLinkTagsQuery) (ListLinkTagsResult, error) {
	tags, err := h.querier.ListLinkTags(ctx, query.ChatID, strings.TrimSpace(query.URL), query.Offset, query.Limit)
	if err != nil {
		return ListLinkTagsResult{}, fmt.Errorf("list link tags: %w", err)
	}

	return ListLinkTagsResult{Tags: slicesx.CloneStrings(tags)}, nil
}
