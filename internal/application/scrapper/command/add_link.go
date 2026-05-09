package command

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/slicesx"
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
		slicesx.CloneStrings(cmd.Tags),
	)
	if err != nil {
		return AddLinkResult{}, fmt.Errorf("add link: %w", err)
	}

	return AddLinkResult{
		ID:   record.ID,
		URL:  record.URL,
		Tags: slicesx.CloneStrings(record.Tags),
	}, nil
}
