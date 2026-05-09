package commands

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/pgerr"
)

func (r *Repository) RegisterChat(ctx context.Context, chatID domain.ChatID) error {
	connection := postgres.GetConnection(ctx, r.db)

	sql, args, err := r.builder.Insert("chats").Columns("id").Values(chatID).ToSql()
	if err != nil {
		return fmt.Errorf("build query register chat chat_id=%d: %w", chatID, err)
	}

	_, err = connection.Exec(ctx, sql, args...)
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

		deleteChatSQL, deleteChatArgs, err := r.builder.
			Delete("chats").
			Where(sq.Eq{"id": chatID}).
			ToSql()
		if err != nil {
			return fmt.Errorf("build query remove chat chat_id=%d: %w", chatID, err)
		}

		commandTag, err := connection.Exec(ctx, deleteChatSQL, deleteChatArgs...)
		if err != nil {
			return fmt.Errorf("remove chat chat_id=%d: %w", chatID, err)
		}

		if commandTag.RowsAffected() == 0 {
			return appscrapper.ErrChatNotFound
		}

		cleanupSQL, cleanupArgs, err := r.builder.
			Delete("links").
			Where(sq.Expr(
				"NOT EXISTS (?)",
				r.builder.
					Select("1").
					From("subscriptions").
					Where("subscriptions.link_id = links.id"),
			)).
			ToSql()
		if err != nil {
			return fmt.Errorf("build query cleanup orphan links after remove chat chat_id=%d: %w", chatID, err)
		}

		_, err = connection.Exec(ctx, cleanupSQL, cleanupArgs...)
		if err != nil {
			return fmt.Errorf("cleanup orphan links after remove chat chat_id=%d: %w", chatID, err)
		}

		return nil
	}); err != nil {
		return fmt.Errorf("remove chat tx: %w", err)
	}

	return nil
}
