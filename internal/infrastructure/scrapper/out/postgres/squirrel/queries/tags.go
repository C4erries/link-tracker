package queries

import (
	"context"
	"errors"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
)

func (q *Querier) ListLinkTags(
	ctx context.Context,
	chatID domain.ChatID,
	url string,
	offset, limit int32,
) ([]string, error) {
	connection := postgres.GetConnection(ctx, q.db)

	linkID, err := q.getSubscriptionLinkID(ctx, connection, chatID, url)
	if err != nil {
		return nil, err
	}

	return q.listSubscriptionTags(ctx, connection, chatID, linkID, offset, limit)
}

func (q *Querier) getSubscriptionLinkID(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkURL string,
) (domain.LinkID, error) {
	if err := q.ensureChatExists(ctx, connection, chatID); err != nil {
		return 0, err
	}

	linkID, err := q.getTrackedLinkIDByURL(ctx, connection, linkURL)
	if err != nil {
		return 0, err
	}

	exists, err := q.subscriptionExists(ctx, connection, chatID, linkID)
	if err != nil {
		return 0, err
	}

	if !exists {
		return 0, appscrapper.ErrLinkNotFound
	}

	return linkID, nil
}

func (q *Querier) getTrackedLinkIDByURL(
	ctx context.Context,
	connection postgres.Connection,
	linkURL string,
) (domain.LinkID, error) {
	sql, args, err := q.builder.
		Select("id").
		From("links").
		Where(sq.Eq{"url": linkURL}).
		ToSql()
	if err != nil {
		return 0, fmt.Errorf("build query select link id url=%q: %w", linkURL, err)
	}

	var linkID domain.LinkID

	err = connection.QueryRow(ctx, sql, args...).Scan(&linkID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, appscrapper.ErrLinkNotFound
		}

		return 0, fmt.Errorf("select link id url=%q: %w", linkURL, err)
	}

	return linkID, nil
}

func (q *Querier) subscriptionExists(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) (bool, error) {
	sql, args, err := q.builder.
		Select("1").
		From("subscriptions").
		Where(sq.Eq{
			"chat_id": chatID,
			"link_id": linkID,
		}).
		Limit(1).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build query check subscription exists chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	var exists int

	err = connection.QueryRow(ctx, sql, args...).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}

		return false, fmt.Errorf("check subscription exists chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	return true, nil
}

func (q *Querier) listSubscriptionTags(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
	offset, limit int32,
) ([]string, error) {
	builder := q.builder.
		Select("tag").
		From("subscription_tags").
		Where(sq.Eq{
			"chat_id": chatID,
			"link_id": linkID,
		}).
		OrderBy("tag")

	builder = applyPagination(builder, offset, limit)

	sql, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build query list subscription tags chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	rows, err := connection.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list subscription tags chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}
	defer rows.Close()

	var tags []string

	for rows.Next() {
		var tag string
		if err = rows.Scan(&tag); err != nil {
			return nil, fmt.Errorf("scan subscription tag chat_id=%d link_id=%d: %w", chatID, linkID, err)
		}

		tags = append(tags, tag)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscription tags chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	return tags, nil
}
