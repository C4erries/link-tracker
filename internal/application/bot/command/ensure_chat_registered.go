package command

import (
	"context"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type EnsureChatRegisteredCommand struct {
	ChatID domain.ChatID
}

type EnsureChatRegisteredHandler struct {
	scrapperGateway ports.ScrapperGateway
}

func NewEnsureChatRegisteredHandler(scrapperGateway ports.ScrapperGateway) (*EnsureChatRegisteredHandler, error) {
	if scrapperGateway == nil {
		return nil, ports.ErrScrapperGatewayNil
	}

	return &EnsureChatRegisteredHandler{
		scrapperGateway: scrapperGateway,
	}, nil
}

func (h *EnsureChatRegisteredHandler) Handle(ctx context.Context, cmd EnsureChatRegisteredCommand) error {
	if err := h.scrapperGateway.EnsureChatRegistered(ctx, cmd.ChatID); err != nil {
		return fmt.Errorf("ensure chat registered: %w", err)
	}

	return nil
}
