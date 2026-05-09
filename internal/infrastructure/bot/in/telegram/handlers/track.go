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

const trackPromptResponseText = "Отправьте URL для начала отслеживания"

var (
	ErrStartTrackUseCaseNil           = errors.New("start track use case is nil")
	ErrEnsureChatRegisteredUseCaseNil = errors.New("ensure chat registered use case is nil")
	ErrTrackProvideTrackURLUseCaseNil = errors.New("track provide track url use case is nil")
)

type StartTrackUseCase interface {
	Handle(ctx context.Context, cmd command.StartTrackCommand) error
}

type EnsureChatRegisteredUseCase interface {
	Handle(ctx context.Context, cmd command.EnsureChatRegisteredCommand) error
}

type TrackProvideTrackURLUseCase interface {
	Handle(ctx context.Context, cmd command.ProvideTrackURLCommand) (command.ProvideTrackURLResult, error)
}

type TrackHandler struct {
	startTrackUseCase           StartTrackUseCase
	ensureChatRegisteredUseCase EnsureChatRegisteredUseCase
	provideTrackURLUseCase      TrackProvideTrackURLUseCase
}

func NewTrackHandler(
	startTrackUseCase StartTrackUseCase,
	ensureChatRegisteredUseCase EnsureChatRegisteredUseCase,
	provideTrackURLUseCase TrackProvideTrackURLUseCase,
) (*TrackHandler, error) {
	if startTrackUseCase == nil {
		return nil, ErrStartTrackUseCaseNil
	}

	if ensureChatRegisteredUseCase == nil {
		return nil, ErrEnsureChatRegisteredUseCaseNil
	}

	if provideTrackURLUseCase == nil {
		return nil, ErrTrackProvideTrackURLUseCaseNil
	}

	return &TrackHandler{
		startTrackUseCase:           startTrackUseCase,
		ensureChatRegisteredUseCase: ensureChatRegisteredUseCase,
		provideTrackURLUseCase:      provideTrackURLUseCase,
	}, nil
}

func (h *TrackHandler) Handle(ctx context.Context, im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	if err := h.ensureChatRegisteredUseCase.Handle(ctx, command.EnsureChatRegisteredCommand{
		ChatID: domain.ChatID(im.ChatID),
	}); err != nil {
		if errors.Is(err, ports.ErrChatNotFound) {
			return telegram.OutgoingMessage{
				ChatID: im.ChatID,
				Text:   chatNotRegisteredResponseText,
			}, nil
		}

		return telegram.OutgoingMessage{}, fmt.Errorf("ensure chat registered: %w", err)
	}

	inlineURL, hasInlineURL := parseTrackInlineURL(im.Text)

	if err := h.startTrackUseCase.Handle(ctx, command.StartTrackCommand{
		ChatID: domain.ChatID(im.ChatID),
	}); err != nil {
		return telegram.OutgoingMessage{}, fmt.Errorf("start track: %w", err)
	}

	if hasInlineURL {
		if _, err := h.provideTrackURLUseCase.Handle(ctx, command.ProvideTrackURLCommand{
			ChatID: domain.ChatID(im.ChatID),
			URL:    inlineURL,
		}); err != nil {
			if errors.Is(err, command.ErrTrackURLInvalid) || errors.Is(err, command.ErrTrackURLUnsupportedSource) {
				return telegram.OutgoingMessage{
					ChatID: im.ChatID,
					Text:   trackURLInvalidResponseText,
				}, nil
			}

			return telegram.OutgoingMessage{}, fmt.Errorf("provide track url: %w", err)
		}

		return telegram.OutgoingMessage{
			ChatID: im.ChatID,
			Text:   trackPromptTagsResponseText,
		}, nil
	}

	return telegram.OutgoingMessage{
		ChatID: im.ChatID,
		Text:   trackPromptResponseText,
	}, nil
}

func parseTrackInlineURL(messageText string) (string, bool) {
	const minFieldsWithArg = 2 // command + argument

	fields := strings.Fields(strings.TrimSpace(messageText))
	if len(fields) < minFieldsWithArg {
		return "", false
	}

	inlineURL := strings.TrimSpace(fields[1])
	if inlineURL == "" {
		return "", false
	}

	return inlineURL, true
}
