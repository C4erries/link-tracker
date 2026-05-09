package command

import (
	"context"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type RemoveLinkTagCommand struct {
	ChatID domain.ChatID
	URL    string
	Tag    string
}

type RemoveLinkTagHandler struct {
	repository ports.LinkTagsRepository
}

func NewRemoveLinkTagHandler(repository ports.LinkTagsRepository) (*RemoveLinkTagHandler, error) {
	if repository == nil {
		return nil, scrapper.ErrRepositoryNil
	}

	return &RemoveLinkTagHandler{repository: repository}, nil
}

func (h *RemoveLinkTagHandler) Handle(ctx context.Context, cmd RemoveLinkTagCommand) error {
	tag := strings.TrimSpace(cmd.Tag)
	if tag == "" {
		return scrapper.ErrTagEmpty
	}

	if err := h.repository.RemoveLinkTag(ctx, cmd.ChatID, strings.TrimSpace(cmd.URL), tag); err != nil {
		return fmt.Errorf("remove link tag: %w", err)
	}

	return nil
}
