package command

import (
	"context"
	"fmt"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type CancelTrackCommand struct {
	ChatID domain.ChatID
}

type CancelTrackHandler struct {
	transactor app.Transactor
	repository ports.TrackRepository
}

func NewCancelTrackHandler(transactor app.Transactor, repository ports.TrackRepository) (*CancelTrackHandler, error) {
	if repository == nil {
		return nil, ports.ErrTrackRepositoryNil
	}

	if transactor == nil {
		return nil, app.ErrTransactorNil
	}

	return &CancelTrackHandler{
		transactor: transactor,
		repository: repository,
	}, nil
}

func (h *CancelTrackHandler) Handle(ctx context.Context, cmd CancelTrackCommand) error {
	if err := h.transactor.WithTx(ctx, func(ctx context.Context) error {
		return h.repository.Update(ctx, cmd.ChatID, func(session *domain.TrackSession) error {
			session.PendingURL = ""
			session.PendingTags = nil
			session.State = domain.TrackStateIdle

			return nil
		})
	}); err != nil {
		return fmt.Errorf("cancel track tx: %w", err)
	}

	return nil
}
