package queries

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
)

func (q *Querier) ListLinks(
	ctx context.Context,
	chatID domain.ChatID,
	offset, limit int32,
) ([]ports.LinkRecord, error) {
	connection := postgres.GetConnection(ctx, q.db)
	if err := ensureChatExists(ctx, connection, chatID); err != nil {
		return nil, err
	}

	return listChatLinks(ctx, connection, chatID, offset, limit)
}

func (q *Querier) ListTrackedLinks(ctx context.Context, offset, limit int32) ([]domain.TrackedLink, error) {
	connection := postgres.GetConnection(ctx, q.db)

	sql, args := withPagination(
		`
			SELECT
				l.id,
				l.url,
				l.source,
				l.last_checked_at,
				l.last_observed_updated_at
			FROM links l
			ORDER BY l.id, l.url
		`,
		nil,
		offset,
		limit,
	)

	rows, err := connection.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list tracked links: %w", err)
	}
	defer rows.Close()

	records := make([]domain.TrackedLink, 0)

	for rows.Next() {
		var (
			trackedLink           domain.TrackedLink
			lastCheckedAt         pgtype.Timestamptz
			lastObservedUpdatedAt pgtype.Timestamptz
		)

		err = rows.Scan(
			&trackedLink.ID,
			&trackedLink.URL,
			&trackedLink.Source,
			&lastCheckedAt,
			&lastObservedUpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan tracked link record: %w", err)
		}

		if lastCheckedAt.Valid {
			trackedLink.LastCheckedAt = lastCheckedAt.Time.UTC()
		}

		if lastObservedUpdatedAt.Valid {
			trackedLink.LastObservedUpdatedAt = lastObservedUpdatedAt.Time.UTC()
		}

		records = append(records, trackedLink)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tracked links: %w", err)
	}

	return records, nil
}

func (q *Querier) FindTrackedLinksForCheck(ctx context.Context, checkedBefore time.Time, limit uint64) ([]domain.TrackedLink, error) {
	connection := postgres.GetConnection(ctx, q.db)

	rows, err := connection.Query(
		ctx,
		`
			SELECT
				l.id,
				l.url,
				l.source,
				l.last_checked_at,
				l.last_observed_updated_at
			FROM links l
			WHERE l.last_checked_at IS NULL OR l.last_checked_at < $1
			ORDER BY l.last_checked_at NULLS FIRST, l.id
			LIMIT $2
		`,
		checkedBefore,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("find tracked links for check: %w", err)
	}
	defer rows.Close()

	records := make([]domain.TrackedLink, 0)

	for rows.Next() {
		var (
			trackedLink           domain.TrackedLink
			lastCheckedAt         pgtype.Timestamptz
			lastObservedUpdatedAt pgtype.Timestamptz
		)

		err = rows.Scan(
			&trackedLink.ID,
			&trackedLink.URL,
			&trackedLink.Source,
			&lastCheckedAt,
			&lastObservedUpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan tracked link record: %w", err)
		}

		if lastCheckedAt.Valid {
			trackedLink.LastCheckedAt = lastCheckedAt.Time.UTC()
		}

		if lastObservedUpdatedAt.Valid {
			trackedLink.LastObservedUpdatedAt = lastObservedUpdatedAt.Time.UTC()
		}

		records = append(records, trackedLink)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tracked links: %w", err)
	}

	return records, nil
}

func ensureChatExists(ctx context.Context, connection postgres.Connection, chatID domain.ChatID) error {
	var exists bool

	err := connection.QueryRow(
		ctx,
		`
			SELECT EXISTS (
				SELECT 1
				FROM chats
				WHERE id = $1
			)
		`,
		chatID,
	).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check chat exists chat_id=%d: %w", chatID, err)
	}

	if !exists {
		return appscrapper.ErrChatNotFound
	}

	return nil
}

func listChatLinks(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	offset, limit int32,
) ([]ports.LinkRecord, error) {
	sql, args := withPagination(
		`
			SELECT
				l.id,
				l.url,
				l.source,
				l.last_checked_at,
				l.last_observed_updated_at,
				COALESCE(
					array_agg(st.tag ORDER BY st.tag) FILTER (WHERE st.tag IS NOT NULL),
					ARRAY[]::text[]
				) AS tags
			FROM subscriptions s
			JOIN links l ON l.id = s.link_id
			LEFT JOIN subscription_tags st
				ON st.chat_id = s.chat_id AND st.link_id = s.link_id
			WHERE s.chat_id = $1
			GROUP BY l.id, l.url, l.source, l.last_checked_at, l.last_observed_updated_at
			ORDER BY l.id, l.url
		`,
		[]any{chatID},
		offset,
		limit,
	)

	rows, err := connection.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list links chat_id=%d: %w", chatID, err)
	}
	defer rows.Close()

	return scanLinkRecords(rows, chatID)
}

func scanLinkRecords(rows pgx.Rows, chatID domain.ChatID) ([]ports.LinkRecord, error) {
	records := make([]ports.LinkRecord, 0)

	for rows.Next() {
		record, err := scanLinkRecord(rows, chatID)
		if err != nil {
			return nil, err
		}

		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate links chat_id=%d: %w", chatID, err)
	}

	return records, nil
}

func scanLinkRecord(rows pgx.Rows, chatID domain.ChatID) (ports.LinkRecord, error) {
	var (
		trackedLink           domain.TrackedLink
		tags                  []string
		lastCheckedAt         pgtype.Timestamptz
		lastObservedUpdatedAt pgtype.Timestamptz
	)

	err := rows.Scan(
		&trackedLink.ID,
		&trackedLink.URL,
		&trackedLink.Source,
		&lastCheckedAt,
		&lastObservedUpdatedAt,
		&tags,
	)
	if err != nil {
		return ports.LinkRecord{}, fmt.Errorf("scan link record chat_id=%d: %w", chatID, err)
	}

	if lastCheckedAt.Valid {
		trackedLink.LastCheckedAt = lastCheckedAt.Time.UTC()
	}

	if lastObservedUpdatedAt.Valid {
		trackedLink.LastObservedUpdatedAt = lastObservedUpdatedAt.Time.UTC()
	}

	return ports.NewLinkRecord(&trackedLink, domain.Subscription{
		ChatID: chatID,
		LinkID: trackedLink.ID,
		Tags:   tags,
	}), nil
}
