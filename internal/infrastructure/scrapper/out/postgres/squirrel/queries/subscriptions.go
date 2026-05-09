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

func (q *Querier) ListSubscriptionsByLinkID(ctx context.Context, linkID domain.LinkID) ([]domain.Subscription, error) {
	connection := postgres.GetConnection(ctx, q.db)

	if err := q.ensureTrackedLinkExists(ctx, connection, linkID); err != nil {
		return nil, err
	}

	sql, args, err := q.builder.
		Select(
			"s.chat_id",
			"s.link_id",
			`COALESCE(
				array_agg(st.tag ORDER BY st.tag) FILTER (WHERE st.tag IS NOT NULL),
				ARRAY[]::text[]
			) AS tags`,
		).
		From("subscriptions s").
		LeftJoin("subscription_tags st ON st.chat_id = s.chat_id AND st.link_id = s.link_id").
		Where(sq.Eq{"s.link_id": linkID}).
		GroupBy("s.chat_id", "s.link_id").
		OrderBy("s.chat_id").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build query list subscriptions link_id=%d: %w", linkID, err)
	}

	rows, err := connection.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions link_id=%d: %w", linkID, err)
	}
	defer rows.Close()

	subscriptions := make([]domain.Subscription, 0)

	for rows.Next() {
		var subscription domain.Subscription

		err = rows.Scan(
			&subscription.ChatID,
			&subscription.LinkID,
			&subscription.Tags,
		)
		if err != nil {
			return nil, fmt.Errorf("scan subscription link_id=%d: %w", linkID, err)
		}

		subscriptions = append(subscriptions, subscription)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscriptions link_id=%d: %w", linkID, err)
	}

	return subscriptions, nil
}

func (q *Querier) ensureTrackedLinkExists(
	ctx context.Context,
	connection postgres.Connection,
	linkID domain.LinkID,
) error {
	sql, args, err := q.builder.
		Select("1").
		From("links").
		Where(sq.Eq{"id": linkID}).
		Limit(1).
		ToSql()
	if err != nil {
		return fmt.Errorf("build query check tracked link exists link_id=%d: %w", linkID, err)
	}

	var exists int

	err = connection.QueryRow(ctx, sql, args...).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return appscrapper.ErrLinkNotFound
		}

		return fmt.Errorf("check tracked link exists link_id=%d: %w", linkID, err)
	}

	return nil
}
