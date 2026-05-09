package command

import (
	"context"
	"errors"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var (
	ErrProcessTrackInputRepositoryNil  = errors.New("process track input repository is nil")
	ErrProcessTrackInputProvideURLNil  = errors.New("process track input provide url use case is nil")
	ErrProcessTrackInputProvideTagsNil = errors.New("process track input provide tags use case is nil")
)

type ProcessTrackInputStatus string

const (
	ProcessTrackInputStatusUnknown           ProcessTrackInputStatus = "unknown"
	ProcessTrackInputStatusAwaitingTags      ProcessTrackInputStatus = "awaiting_tags"
	ProcessTrackInputStatusCompleted         ProcessTrackInputStatus = "completed"
	ProcessTrackInputStatusNoActiveFlow      ProcessTrackInputStatus = "no_active_flow"
	ProcessTrackInputStatusURLInvalid        ProcessTrackInputStatus = "url_invalid"
	ProcessTrackInputStatusTagsInvalid       ProcessTrackInputStatus = "tags_invalid"
	ProcessTrackInputStatusDuplicateLink     ProcessTrackInputStatus = "duplicate_link"
	ProcessTrackInputStatusChatNotRegistered ProcessTrackInputStatus = "chat_not_registered"
)

type ProcessTrackInputCommand struct {
	ChatID domain.ChatID
	Text   string
	Values []string
}

type ProcessTrackInputResult struct {
	Status ProcessTrackInputStatus
}

type ProcessTrackInputProvideURLUseCase interface {
	Handle(ctx context.Context, cmd ProvideTrackURLCommand) (ProvideTrackURLResult, error)
}

type ProcessTrackInputProvideTagsUseCase interface {
	Handle(ctx context.Context, cmd ProvideTrackTagsCommand) (ProvideTrackTagsResult, error)
}

type ProcessTrackInputHandler struct {
	repository              ports.TrackRepository
	provideTrackURLUseCase  ProcessTrackInputProvideURLUseCase
	provideTrackTagsUseCase ProcessTrackInputProvideTagsUseCase
}

func NewProcessTrackInputHandler(
	repository ports.TrackRepository,
	provideTrackURLUseCase ProcessTrackInputProvideURLUseCase,
	provideTrackTagsUseCase ProcessTrackInputProvideTagsUseCase,
) (*ProcessTrackInputHandler, error) {
	if repository == nil {
		return nil, ErrProcessTrackInputRepositoryNil
	}

	if provideTrackURLUseCase == nil {
		return nil, ErrProcessTrackInputProvideURLNil
	}

	if provideTrackTagsUseCase == nil {
		return nil, ErrProcessTrackInputProvideTagsNil
	}

	return &ProcessTrackInputHandler{
		repository:              repository,
		provideTrackURLUseCase:  provideTrackURLUseCase,
		provideTrackTagsUseCase: provideTrackTagsUseCase,
	}, nil
}

func (h *ProcessTrackInputHandler) Handle(ctx context.Context, cmd ProcessTrackInputCommand) (ProcessTrackInputResult, error) {
	trackSession, err := h.repository.Get(ctx, cmd.ChatID)
	if err != nil {
		return ProcessTrackInputResult{}, fmt.Errorf("get track session: %w", err)
	}

	switch trackSession.State {
	case domain.TrackStateAwaitingURL:
		return h.handleAwaitingURL(ctx, cmd)
	case domain.TrackStateAwaitingTags:
		return h.handleAwaitingTags(ctx, cmd)
	case domain.TrackStateIdle:
		return ProcessTrackInputResult{Status: ProcessTrackInputStatusNoActiveFlow}, nil
	default:
		return ProcessTrackInputResult{Status: ProcessTrackInputStatusNoActiveFlow}, nil
	}
}

func (h *ProcessTrackInputHandler) handleAwaitingURL(ctx context.Context, cmd ProcessTrackInputCommand) (ProcessTrackInputResult, error) {
	_, err := h.provideTrackURLUseCase.Handle(ctx, ProvideTrackURLCommand{
		ChatID: cmd.ChatID,
		URL:    cmd.Text,
	})
	if err != nil {
		if errors.Is(err, ErrTrackURLInvalid) || errors.Is(err, ErrTrackURLUnsupportedSource) {
			return ProcessTrackInputResult{Status: ProcessTrackInputStatusURLInvalid}, nil
		}

		if errors.Is(err, ErrTrackStateAwaitingURLRequired) {
			return ProcessTrackInputResult{Status: ProcessTrackInputStatusNoActiveFlow}, nil
		}

		return ProcessTrackInputResult{}, fmt.Errorf("provide track url: %w", err)
	}

	return ProcessTrackInputResult{Status: ProcessTrackInputStatusAwaitingTags}, nil
}

func (h *ProcessTrackInputHandler) handleAwaitingTags(ctx context.Context, cmd ProcessTrackInputCommand) (ProcessTrackInputResult, error) {
	_, err := h.provideTrackTagsUseCase.Handle(ctx, ProvideTrackTagsCommand{
		ChatID: cmd.ChatID,
		Tags:   cloneValues(cmd.Values),
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrTrackTagTooLong):
			return ProcessTrackInputResult{Status: ProcessTrackInputStatusTagsInvalid}, nil
		case errors.Is(err, ErrTrackStateAwaitingTagsRequired):
			return ProcessTrackInputResult{Status: ProcessTrackInputStatusNoActiveFlow}, nil
		case errors.Is(err, ErrLinkAlreadyTracked):
			return ProcessTrackInputResult{Status: ProcessTrackInputStatusDuplicateLink}, nil
		case errors.Is(err, ports.ErrLinkNotFound):
			return ProcessTrackInputResult{Status: ProcessTrackInputStatusURLInvalid}, nil
		case errors.Is(err, ports.ErrChatNotFound):
			return ProcessTrackInputResult{Status: ProcessTrackInputStatusChatNotRegistered}, nil
		default:
			return ProcessTrackInputResult{}, fmt.Errorf("provide track tags: %w", err)
		}
	}

	return ProcessTrackInputResult{Status: ProcessTrackInputStatusCompleted}, nil
}

func cloneValues(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	out := make([]string, len(values))
	copy(out, values)

	return out
}
