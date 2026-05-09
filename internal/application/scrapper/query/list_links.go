package query

import (
	"context"
	"errors"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/slicesx"
)

var ErrLinksQuerierNil = errors.New("links querier is nil")

type ListLinksQuery struct {
	ChatID domain.ChatID
	Offset int32
	Limit  int32
}

type ListLinksResultItem struct {
	ID   int64
	URL  string
	Tags []string
}

type ListLinksResult struct {
	Links []ListLinksResultItem
	Size  int32
}

type LinksQuerier interface {
	ListLinks(ctx context.Context, chatID domain.ChatID, offset, limit int32) ([]ports.LinkRecord, error)
}

type ListLinksHandler struct {
	querier LinksQuerier
}

func NewListLinksHandler(querier LinksQuerier) (*ListLinksHandler, error) {
	if querier == nil {
		return nil, ErrLinksQuerierNil
	}

	return &ListLinksHandler{querier: querier}, nil
}

func (h *ListLinksHandler) Handle(ctx context.Context, q ListLinksQuery) (ListLinksResult, error) {
	records, err := h.querier.ListLinks(ctx, q.ChatID, q.Offset, q.Limit)
	if err != nil {
		return ListLinksResult{}, fmt.Errorf("list links: %w", err)
	}

	links := make([]ListLinksResultItem, 0, len(records))
	for i := range records {
		record := &records[i]
		links = append(links, ListLinksResultItem{
			ID:   record.ID,
			URL:  record.URL,
			Tags: slicesx.CloneStrings(record.Tags),
		})
	}

	return ListLinksResult{
		Links: links,
		Size:  safeInt32Size(len(links)),
	}, nil
}

//nolint:gosec // bounded conversion to int32.
func safeInt32Size(size int) int32 {
	const maxInt32 = int(^uint32(0) >> 1)
	if size > maxInt32 {
		return int32(maxInt32)
	}

	return int32(size)
}
