package command

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type AddLinkCommand struct {
	ChatID domain.ChatID
	URL    string
	Tags   []string
}

type AddLinkResult struct {
	ID   int64
	URL  string
	Tags []string
}

type AddLinkHandler struct {
	repository      ports.Repository
	metadataFetcher ports.LinkMetadataFetcher
}

func NewAddLinkHandler(repository ports.Repository, metadataFetcher ports.LinkMetadataFetcher) (*AddLinkHandler, error) {
	if repository == nil {
		return nil, scrapper.ErrRepositoryNil
	}

	if metadataFetcher == nil {
		return nil, ports.ErrLinkMetadataFetcherNil
	}

	return &AddLinkHandler{
		repository:      repository,
		metadataFetcher: metadataFetcher,
	}, nil
}

func (h *AddLinkHandler) Handle(ctx context.Context, cmd AddLinkCommand) (AddLinkResult, error) {
	linkURL := strings.TrimSpace(cmd.URL)

	_, err := h.metadataFetcher.FetchLastUpdatedAt(ctx, domain.TrackedLink{
		URL:    linkURL,
		Source: domain.LinkSourceUnknown,
	})
	if err != nil {
		if errors.Is(err, ports.ErrLinkResourceNotFound) {
			return AddLinkResult{}, scrapper.ErrLinkNotFound
		}

		if errors.Is(err, ports.ErrLinkUnsupportedSource) {
			return AddLinkResult{}, scrapper.ErrLinkUnsupportedSource
		}

		return AddLinkResult{}, fmt.Errorf("fetch link metadata: %w", err)
	}

	record, err := h.repository.AddLink(
		ctx,
		cmd.ChatID,
		linkURL,
		slices.Clone(cmd.Tags),
	)
	if err != nil {
		return AddLinkResult{}, fmt.Errorf("add link: %w", err)
	}

	return AddLinkResult{
		ID:   record.ID,
		URL:  record.URL,
		Tags: slices.Clone(record.Tags),
	}, nil
}
