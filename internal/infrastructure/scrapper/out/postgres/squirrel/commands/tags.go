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

func (r *Repository) AddLinkTag(ctx context.Context, chatID domain.ChatID, url, tag string) error {
	tx := postgres.NewTxBeginner(r.db)

	if err := tx.WithTx(ctx, func(ctx context.Context) error {
		connection := postgres.GetConnection(ctx, r.db)

		linkID, err := r.getSubscriptionLinkID(ctx, connection, chatID, url)
		if err != nil {
			return err
		}

		sql, args, err := r.builder.
			Insert("subscription_tags").
			Columns("chat_id", "link_id", "tag").
			Values(chatID, linkID, tag).
			ToSql()
		if err != nil {
			return fmt.Errorf("build query insert link tag chat_id=%d link_id=%d tag=%q: %w", chatID, linkID, tag, err)
		}

		_, err = connection.Exec(ctx, sql, args...)
		if err != nil {
			if pgerr.IsUniqueViolation(err) {
				return appscrapper.ErrTagAlreadyExists
			}

			return fmt.Errorf("insert link tag chat_id=%d link_id=%d tag=%q: %w", chatID, linkID, tag, err)
		}

		return nil
	}); err != nil {
		return fmt.Errorf("add link tag tx: %w", err)
	}

	return nil
}

func (r *Repository) RemoveLinkTag(ctx context.Context, chatID domain.ChatID, url, tag string) error {
	tx := postgres.NewTxBeginner(r.db)

	if err := tx.WithTx(ctx, func(ctx context.Context) error {
		connection := postgres.GetConnection(ctx, r.db)

		linkID, err := r.getSubscriptionLinkID(ctx, connection, chatID, url)
		if err != nil {
			return err
		}

		sql, args, err := r.builder.
			Delete("subscription_tags").
			Where(sq.Eq{
				"chat_id": chatID,
				"link_id": linkID,
				"tag":     tag,
			}).
			ToSql()
		if err != nil {
			return fmt.Errorf("build query delete link tag chat_id=%d link_id=%d tag=%q: %w", chatID, linkID, tag, err)
		}

		commandTag, err := connection.Exec(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("delete link tag chat_id=%d link_id=%d tag=%q: %w", chatID, linkID, tag, err)
		}

		if commandTag.RowsAffected() == 0 {
			return appscrapper.ErrTagNotFound
		}

		return nil
	}); err != nil {
		return fmt.Errorf("remove link tag tx: %w", err)
	}

	return nil
}

func (r *Repository) getSubscriptionLinkID(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkURL string,
) (domain.LinkID, error) {
	if err := r.ensureChatExists(ctx, connection, chatID); err != nil {
		return 0, err
	}

	trackedLink, err := r.getTrackedLinkByURL(ctx, connection, linkURL)
	if err != nil {
		return 0, err
	}

	exists, err := r.subscriptionExists(ctx, connection, chatID, trackedLink.ID)
	if err != nil {
		return 0, err
	}

	if !exists {
		return 0, appscrapper.ErrLinkNotFound
	}

	return trackedLink.ID, nil
}
