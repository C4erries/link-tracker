package command

import (
	"context"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type UnregisterChatCommand struct {
	ChatID domain.ChatID
}

type UnregisterChatHandler struct {
	repository ports.Repository
}

func NewUnregisterChatHandler(repository ports.Repository) (*UnregisterChatHandler, error) {
	if repository == nil {
		return nil, scrapper.ErrRepositoryNil
	}

	return &UnregisterChatHandler{repository: repository}, nil
}

func (h *UnregisterChatHandler) Handle(ctx context.Context, cmd UnregisterChatCommand) error {
	if err := h.repository.RemoveChat(ctx, cmd.ChatID); err != nil {
		return fmt.Errorf("remove chat: %w", err)
	}

	return nil
}
