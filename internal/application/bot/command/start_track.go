package command

import (
	"context"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type StartTrackCommand struct {
	ChatID domain.ChatID
}

type StartTrackHandler struct {
	repository ports.TrackRepository
	tx         app.Tx
}

func NewStartTrackHandler(repository ports.TrackRepository, tx app.Tx) (*StartTrackHandler, error) {
	if repository == nil {
		return nil, ports.ErrTrackRepositoryNil
	}

	if tx == nil {
		return nil, app.ErrTxNil
	}

	return &StartTrackHandler{
		repository: repository,
		tx:         tx,
	}, nil
}

func (h *StartTrackHandler) Handle(ctx context.Context, cmd StartTrackCommand) error {
	err := h.tx.WithTx(ctx, func(ctx context.Context) error {
		return h.repository.Update(ctx, cmd.ChatID, func(session *domain.TrackSession) error {
			session.PendingURL = ""
			session.PendingTags = nil
			session.State = domain.TrackStateAwaitingURL

			return nil
		})
	})
	if err != nil {
		return err
	}

	return nil
}
