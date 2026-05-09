//nolint:dupl // distinct command handler with own use case despite similar shape.
package handlers

import (
	"context"
	"errors"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

const startResponseText = "Привет!\nИспользуй /help, чтобы узнать все команды."

var ErrRegisterChatUseCaseNil = errors.New("register chat use case is nil")

type RegisterChatUseCase interface {
	Handle(ctx context.Context, cmd command.RegisterChatCommand) error
}

type StartHandler struct {
	registerChatUseCase RegisterChatUseCase
}

func NewStartHandler(registerChatUseCase RegisterChatUseCase) (*StartHandler, error) {
	if registerChatUseCase == nil {
		return nil, ErrRegisterChatUseCaseNil
	}

	return &StartHandler{
		registerChatUseCase: registerChatUseCase,
	}, nil
}

func (h *StartHandler) Handle(ctx context.Context, im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	if err := h.registerChatUseCase.Handle(ctx, command.RegisterChatCommand{ChatID: domain.ChatID(im.ChatID)}); err != nil {
		return telegram.OutgoingMessage{}, fmt.Errorf("register chat: %w", err)
	}

	return telegram.OutgoingMessage{ChatID: im.ChatID, Text: startResponseText}, nil
}
