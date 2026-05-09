package queries

import (
	"context"
	"fmt"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
)

func (q *Querier) ListSubscriptionsByLinkID(ctx context.Context, linkID domain.LinkID) ([]domain.Subscription, error) {
	connection := postgres.GetConnection(ctx, q.db)

	var exists bool

	err := connection.QueryRow(
		ctx,
		`
			SELECT EXISTS (
				SELECT 1
				FROM links
				WHERE id = $1
			)
		`,
		linkID,
	).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("check tracked link exists link_id=%d: %w", linkID, err)
	}

	if !exists {
		return nil, appscrapper.ErrLinkNotFound
	}

	rows, err := connection.Query(
		ctx,
		`
			SELECT
				s.chat_id,
				s.link_id,
				COALESCE(
					array_agg(st.tag ORDER BY st.tag) FILTER (WHERE st.tag IS NOT NULL),
					ARRAY[]::text[]
				) AS tags
			FROM subscriptions s
			LEFT JOIN subscription_tags st
				ON st.chat_id = s.chat_id AND st.link_id = s.link_id
			WHERE s.link_id = $1
			GROUP BY s.chat_id, s.link_id
			ORDER BY s.chat_id
		`,
		linkID,
	)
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
