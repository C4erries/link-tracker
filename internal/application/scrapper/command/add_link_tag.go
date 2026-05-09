package command

import (
	"context"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type AddLinkTagCommand struct {
	ChatID domain.ChatID
	URL    string
	Tag    string
}

type AddLinkTagHandler struct {
	repository ports.LinkTagsRepository
}

func NewAddLinkTagHandler(repository ports.LinkTagsRepository) (*AddLinkTagHandler, error) {
	if repository == nil {
		return nil, scrapper.ErrRepositoryNil
	}

	return &AddLinkTagHandler{repository: repository}, nil
}

func (h *AddLinkTagHandler) Handle(ctx context.Context, cmd AddLinkTagCommand) error {
	tag := strings.TrimSpace(cmd.Tag)
	if tag == "" {
		return scrapper.ErrTagEmpty
	}

	if err := h.repository.AddLinkTag(ctx, cmd.ChatID, strings.TrimSpace(cmd.URL), tag); err != nil {
		return fmt.Errorf("add link tag: %w", err)
	}

	return nil
}
