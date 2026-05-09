package command

import (
	"context"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type UntrackCommand struct {
	ChatID domain.ChatID
	URL    string
}

type UntrackHandler struct {
	scrapperGateway ports.ScrapperGateway
}

func NewUntrackHandler(scrapperGateway ports.ScrapperGateway) (*UntrackHandler, error) {
	if scrapperGateway == nil {
		return nil, ports.ErrScrapperGatewayNil
	}

	return &UntrackHandler{
		scrapperGateway: scrapperGateway,
	}, nil
}

func (h *UntrackHandler) Handle(ctx context.Context, cmd UntrackCommand) error {
	if err := h.scrapperGateway.RemoveLink(ctx, cmd.ChatID, cmd.URL); err != nil {
		return fmt.Errorf("remove link: %w", err)
	}

	return nil
}
