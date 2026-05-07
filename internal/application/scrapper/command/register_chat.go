package command

import (
	"context"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type RegisterChatCommand struct {
	ChatID domain.ChatID
}

type RegisterChatHandler struct {
	repository ports.Repository
}

func NewRegisterChatHandler(repository ports.Repository) (*RegisterChatHandler, error) {
	if repository == nil {
		return nil, scrapper.ErrRepositoryNil
	}

	return &RegisterChatHandler{repository: repository}, nil
}

func (h *RegisterChatHandler) Handle(ctx context.Context, cmd RegisterChatCommand) error {
	return h.repository.RegisterChat(ctx, cmd.ChatID)
}
