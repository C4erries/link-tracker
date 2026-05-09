package command

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

const (
	maxTrackTagLen = 100
)

var (
	ErrTrackStateAwaitingTagsRequired = errors.New("track state must be awaiting_tags")
	ErrTrackPendingURLEmpty           = errors.New("track pending url is empty")
	ErrTrackTagTooLong                = errors.New("track tag is too long")
	ErrLinkAlreadyTracked             = errors.New("link already tracked")
)

type ProvideTrackTagsCommand struct {
	ChatID domain.ChatID
	Tags   []string
}

type ProvideTrackTagsResult struct {
	NewState domain.TrackState
}

type ProvideTrackTagsHandler struct {
	repository      ports.TrackRepository
	scrapperGateway ports.ScrapperGateway
	transactor      app.Transactor
}

func NewProvideTrackTagsHandler(
	transactor app.Transactor,
	repository ports.TrackRepository,
	scrapperGateway ports.ScrapperGateway,
) (*ProvideTrackTagsHandler, error) {
	if repository == nil {
		return nil, ports.ErrTrackRepositoryNil
	}

	if transactor == nil {
		return nil, app.ErrTransactorNil
	}

	if scrapperGateway == nil {
		return nil, ports.ErrScrapperGatewayNil
	}

	return &ProvideTrackTagsHandler{
		repository:      repository,
		scrapperGateway: scrapperGateway,
		transactor:      transactor,
	}, nil
}

func (h *ProvideTrackTagsHandler) Handle(ctx context.Context, cmd ProvideTrackTagsCommand) (ProvideTrackTagsResult, error) {
	var (
		pendingURL     string
		normalizedTags []string
	)

	err := h.repository.Update(ctx, cmd.ChatID, func(session *domain.TrackSession) error {
		if session.State != domain.TrackStateAwaitingTags {
			return ErrTrackStateAwaitingTagsRequired
		}

		if session.PendingURL == "" {
			return ErrTrackPendingURLEmpty
		}

		tags, err := normalizeTrackTags(cmd.Tags)
		if err != nil {
			return err
		}

		pendingURL = session.PendingURL
		normalizedTags = tags

		return nil
	})
	if err != nil {
		return ProvideTrackTagsResult{}, fmt.Errorf("update track session: %w", err)
	}

	err = h.transactor.WithTx(ctx, func(ctx context.Context) error {
		if addErr := h.scrapperGateway.AddLink(ctx, cmd.ChatID, pendingURL, normalizedTags); addErr != nil {
			if errors.Is(addErr, ports.ErrLinkAlreadyTracked) {
				return ErrLinkAlreadyTracked
			}

			return fmt.Errorf("add link: %w", addErr)
		}

		return h.repository.Update(ctx, cmd.ChatID, func(session *domain.TrackSession) error {
			session.State = domain.TrackStateIdle
			session.PendingURL = ""
			session.PendingTags = nil

			return nil
		})
	})
	if err != nil {
		return ProvideTrackTagsResult{}, fmt.Errorf("provide track tags tx: %w", err)
	}

	return ProvideTrackTagsResult{
		NewState: domain.TrackStateIdle,
	}, nil
}

func normalizeTrackTags(tags []string) ([]string, error) {
	return normalizeTrackValues(tags, maxTrackTagLen, ErrTrackTagTooLong)
}

func normalizeTrackValues(values []string, maxLen int, tooLongErr error) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}

	unique := make(map[string]struct{}, len(values))
	normalized := make([]string, 0, len(values))

	for _, raw := range values {
		value := strings.ToLower(strings.TrimSpace(raw))
		if value == "" {
			continue
		}

		if utf8.RuneCountInString(value) > maxLen {
			return nil, fmt.Errorf("%w: max=%d", tooLongErr, maxLen)
		}

		if _, exists := unique[value]; exists {
			continue
		}

		unique[value] = struct{}{}
		normalized = append(normalized, value)
	}

	return normalized, nil
}
