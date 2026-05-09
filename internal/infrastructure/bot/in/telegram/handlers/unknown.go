package handlers

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

const (
	unknownCommandResponseText        = "Неизвестная команда.\nИспользуйте /help"
	trackURLInvalidResponseText       = "Некорректная ссылка. Отправьте ссылку на GitHub-репозиторий или вопрос StackOverflow."
	trackPromptTagsResponseText       = "Ссылка принята. Отправьте теги через запятую (необязательно). Чтобы пропустить, отправьте -"
	trackCompletedResponseText        = "Отслеживание ссылки включено."
	trackTagsValidationFailedResponse = "Некорректный формат тегов."
	trackDuplicateLinkResponseText    = "Ссылка уже отслеживается"
)

var ErrProcessTrackInputUseCaseNil = errors.New("process track input use case is nil")

type ProcessTrackInputUseCase interface {
	Handle(ctx context.Context, cmd command.ProcessTrackInputCommand) (command.ProcessTrackInputResult, error)
}

type UnknownHandler struct {
	processTrackInputUseCase ProcessTrackInputUseCase
}

func NewUnknownHandler(processTrackInputUseCase ProcessTrackInputUseCase) (*UnknownHandler, error) {
	if processTrackInputUseCase == nil {
		return nil, ErrProcessTrackInputUseCaseNil
	}

	return &UnknownHandler{
		processTrackInputUseCase: processTrackInputUseCase,
	}, nil
}

func (h *UnknownHandler) Handle(ctx context.Context, im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	if telegram.IsCommand(im.Text) {
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: unknownCommandResponseText}, nil
	}

	result, err := h.processTrackInputUseCase.Handle(ctx, command.ProcessTrackInputCommand{
		ChatID: domain.ChatID(im.ChatID),
		Text:   im.Text,
		Values: parseTrackValues(im.Text),
	})
	if err != nil {
		return telegram.OutgoingMessage{}, fmt.Errorf("process track input: %w", err)
	}

	switch result.Status {
	case command.ProcessTrackInputStatusUnknown:
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: unknownCommandResponseText}, nil
	case command.ProcessTrackInputStatusAwaitingTags:
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: trackPromptTagsResponseText}, nil
	case command.ProcessTrackInputStatusCompleted:
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: trackCompletedResponseText}, nil
	case command.ProcessTrackInputStatusNoActiveFlow:
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: unknownCommandResponseText}, nil
	case command.ProcessTrackInputStatusURLInvalid:
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: trackURLInvalidResponseText}, nil
	case command.ProcessTrackInputStatusTagsInvalid:
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: trackTagsValidationFailedResponse}, nil
	case command.ProcessTrackInputStatusDuplicateLink:
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: trackDuplicateLinkResponseText}, nil
	case command.ProcessTrackInputStatusChatNotRegistered:
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: chatNotRegisteredResponseText}, nil
	default:
		return telegram.OutgoingMessage{ChatID: im.ChatID, Text: unknownCommandResponseText}, nil
	}
}

func parseTrackValues(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" || text == "-" {
		return nil
	}

	parts := strings.Split(text, ",")
	if len(parts) == 0 {
		return nil
	}

	values := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}

		values = append(values, value)
	}

	return values
}
