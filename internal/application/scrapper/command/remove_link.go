package command

import (
	"context"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/slicesx"
)

type RemoveLinkCommand struct {
	ChatID domain.ChatID
	URL    string
}

type RemoveLinkResult struct {
	ID   int64
	URL  string
	Tags []string
}

type RemoveLinkHandler struct {
	repository ports.Repository
}

func NewRemoveLinkHandler(repository ports.Repository) (*RemoveLinkHandler, error) {
	if repository == nil {
		return nil, scrapper.ErrRepositoryNil
	}

	return &RemoveLinkHandler{repository: repository}, nil
}

func (h *RemoveLinkHandler) Handle(ctx context.Context, cmd RemoveLinkCommand) (RemoveLinkResult, error) {
	record, err := h.repository.RemoveLink(ctx, cmd.ChatID, strings.TrimSpace(cmd.URL))
	if err != nil {
		return RemoveLinkResult{}, fmt.Errorf("remove link: %w", err)
	}

	return RemoveLinkResult{
		ID:   record.ID,
		URL:  record.URL,
		Tags: slicesx.CloneStrings(record.Tags),
	}, nil
}
