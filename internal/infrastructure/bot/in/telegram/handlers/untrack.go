package handlers

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

const (
	untrackUsageResponseText   = "Использование: /untrack <url>"
	untrackSuccessResponseText = "Ссылка удалена из отслеживаемых."
	untrackLinkNotTrackedText  = "Ссылка не отслеживается."
)

var ErrUntrackUseCaseNil = errors.New("untrack use case is nil")

type UntrackUseCase interface {
	Handle(ctx context.Context, cmd command.UntrackCommand) error
}

type UntrackHandler struct {
	untrackUseCase UntrackUseCase
}

func NewUntrackHandler(untrackUseCase UntrackUseCase) (*UntrackHandler, error) {
	if untrackUseCase == nil {
		return nil, ErrUntrackUseCaseNil
	}

	return &UntrackHandler{
		untrackUseCase: untrackUseCase,
	}, nil
}

func (h *UntrackHandler) Handle(ctx context.Context, im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	url, ok := parseUntrackURL(im.Text)
	if !ok {
		return telegram.OutgoingMessage{
			ChatID: im.ChatID,
			Text:   untrackUsageResponseText,
		}, nil
	}

	if err := h.untrackUseCase.Handle(ctx, command.UntrackCommand{
		ChatID: domain.ChatID(im.ChatID),
		URL:    url,
	}); err != nil {
		if errors.Is(err, ports.ErrChatNotFound) {
			return telegram.OutgoingMessage{
				ChatID: im.ChatID,
				Text:   chatNotRegisteredResponseText,
			}, nil
		}

		if errors.Is(err, ports.ErrLinkNotTracked) {
			return telegram.OutgoingMessage{
				ChatID: im.ChatID,
				Text:   untrackLinkNotTrackedText,
			}, nil
		}

		return telegram.OutgoingMessage{}, fmt.Errorf("untrack: %w", err)
	}

	return telegram.OutgoingMessage{
		ChatID: im.ChatID,
		Text:   untrackSuccessResponseText,
	}, nil
}

func parseUntrackURL(messageText string) (string, bool) {
	const minFieldsWithArg = 2 // command + argument

	fields := strings.Fields(strings.TrimSpace(messageText))
	if len(fields) < minFieldsWithArg {
		return "", false
	}

	url := strings.TrimSpace(fields[1])
	if url == "" {
		return "", false
	}

	return url, true
}
