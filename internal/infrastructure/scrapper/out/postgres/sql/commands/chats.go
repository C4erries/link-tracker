package commands

import (
	"context"
	"fmt"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/pgerr"
)

func (r *Repository) RegisterChat(ctx context.Context, chatID domain.ChatID) error {
	connection := postgres.GetConnection(ctx, r.db)

	_, err := connection.Exec(
		ctx,
		`
			INSERT INTO chats (id)
			VALUES ($1)
		`,
		chatID,
	)
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return appscrapper.ErrChatAlreadyExists
		}

		return fmt.Errorf("register chat chat_id=%d: %w", chatID, err)
	}

	return nil
}

func (r *Repository) RemoveChat(ctx context.Context, chatID domain.ChatID) error {
	tx := postgres.NewTxBeginner(r.db)

	if err := tx.WithTx(ctx, func(ctx context.Context) error {
		connection := postgres.GetConnection(ctx, r.db)

		commandTag, err := connection.Exec(
			ctx,
			`
				DELETE FROM chats
				WHERE id = $1
			`,
			chatID,
		)
		if err != nil {
			return fmt.Errorf("remove chat chat_id=%d: %w", chatID, err)
		}

		if commandTag.RowsAffected() == 0 {
			return appscrapper.ErrChatNotFound
		}

		_, err = connection.Exec(
			ctx,
			`
				DELETE FROM links l
				WHERE NOT EXISTS (
					SELECT 1
					FROM subscriptions s
					WHERE s.link_id = l.id
				)
			`,
		)
		if err != nil {
			return fmt.Errorf("cleanup orphan links after remove chat chat_id=%d: %w", chatID, err)
		}

		return nil
	}); err != nil {
		return fmt.Errorf("remove chat tx: %w", err)
	}

	return nil
}
