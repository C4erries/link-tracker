package command

import (
	"context"
	"fmt"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type StartTrackCommand struct {
	ChatID domain.ChatID
}

type StartTrackHandler struct {
	repository ports.TrackRepository
	transactor app.Transactor
}

func NewStartTrackHandler(repository ports.TrackRepository, transactor app.Transactor) (*StartTrackHandler, error) {
	if repository == nil {
		return nil, ports.ErrTrackRepositoryNil
	}

	if transactor == nil {
		return nil, app.ErrTransactorNil
	}

	return &StartTrackHandler{
		repository: repository,
		transactor: transactor,
	}, nil
}

func (h *StartTrackHandler) Handle(ctx context.Context, cmd StartTrackCommand) error {
	err := h.transactor.WithTx(ctx, func(ctx context.Context) error {
		return h.repository.Update(ctx, cmd.ChatID, func(session *domain.TrackSession) error {
			session.PendingURL = ""
			session.PendingTags = nil
			session.State = domain.TrackStateAwaitingURL

			return nil
		})
	})
	if err != nil {
		return fmt.Errorf("start track tx: %w", err)
	}

	return nil
}
