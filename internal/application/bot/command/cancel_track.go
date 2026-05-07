package command

import (
	"context"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type CancelTrackCommand struct {
	ChatID domain.ChatID
}

type CancelTrackHandler struct {
	tx         app.Tx
	repository ports.TrackRepository
}

func NewCancelTrackHandler(tx app.Tx, repository ports.TrackRepository) (*CancelTrackHandler, error) {
	if repository == nil {
		return nil, ports.ErrTrackRepositoryNil
	}

	if tx == nil {
		return nil, app.ErrTxNil
	}

	return &CancelTrackHandler{
		tx:         tx,
		repository: repository,
	}, nil
}

func (h *CancelTrackHandler) Handle(ctx context.Context, cmd CancelTrackCommand) error {
	err := h.tx.WithTx(ctx, func(ctx context.Context) error {
		return h.repository.Update(ctx, cmd.ChatID, func(session *domain.TrackSession) error {
			session.PendingURL = ""
			session.PendingTags = nil
			session.State = domain.TrackStateIdle

			return nil
		})
	})

	return err
}
