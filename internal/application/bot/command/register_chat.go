package command

import (
	"context"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type RegisterChatCommand struct {
	ChatID domain.ChatID
}

type RegisterChatHandler struct {
	scrapperGateway ports.ScrapperGateway
}

func NewRegisterChatHandler(scrapperGateway ports.ScrapperGateway) (*RegisterChatHandler, error) {
	if scrapperGateway == nil {
		return nil, ports.ErrScrapperGatewayNil
	}

	return &RegisterChatHandler{
		scrapperGateway: scrapperGateway,
	}, nil
}

func (h *RegisterChatHandler) Handle(ctx context.Context, cmd RegisterChatCommand) error {
	if err := h.scrapperGateway.RegisterChat(ctx, cmd.ChatID); err != nil {
		return fmt.Errorf("register chat: %w", err)
	}

	return nil
}
