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

const cancelSuccessResponseText = "Отслеживание отменено."

var ErrCancelTrackUseCaseNil = errors.New("cancel track use case is nil")

type CancelTrackUseCase interface {
	Handle(ctx context.Context, cmd command.CancelTrackCommand) error
}

type CancelHandler struct {
	cancelTrackUseCase CancelTrackUseCase
}

func NewCancelHandler(cancelTrackUseCase CancelTrackUseCase) (*CancelHandler, error) {
	if cancelTrackUseCase == nil {
		return nil, ErrCancelTrackUseCaseNil
	}

	return &CancelHandler{
		cancelTrackUseCase: cancelTrackUseCase,
	}, nil
}

func (h *CancelHandler) Handle(ctx context.Context, im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	if err := h.cancelTrackUseCase.Handle(ctx, command.CancelTrackCommand{
		ChatID: domain.ChatID(im.ChatID),
	}); err != nil {
		return telegram.OutgoingMessage{}, fmt.Errorf("cancel track: %w", err)
	}

	return telegram.OutgoingMessage{
		ChatID: im.ChatID,
		Text:   cancelSuccessResponseText,
	}, nil
}
