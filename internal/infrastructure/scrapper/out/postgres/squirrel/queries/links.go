package queries

import (
	"context"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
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
	if err := q.ensureChatExists(ctx, connection, chatID); err != nil {
		return nil, err
	}

	return q.listChatLinks(ctx, connection, chatID, offset, limit)
}

func (q *Querier) ListTrackedLinks(ctx context.Context, offset, limit int32) ([]domain.TrackedLink, error) {
	connection := postgres.GetConnection(ctx, q.db)

	builder := q.builder.
		Select(
			"l.id",
			"l.url",
			"l.source",
			"l.last_checked_at",
			"l.last_observed_updated_at",
		).
		From("links l").
		OrderBy("l.id", "l.url")

	builder = applyPagination(builder, offset, limit)

	sql, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build query list tracked links: %w", err)
	}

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

	sql, args, err := q.builder.
		Select(
			"l.id",
			"l.url",
			"l.source",
			"l.last_checked_at",
			"l.last_observed_updated_at",
		).
		From("links l").
		Where(sq.Or{
			sq.Expr("l.last_checked_at IS NULL"),
			sq.Lt{"l.last_checked_at": checkedBefore},
		}).
		OrderBy("l.last_checked_at NULLS FIRST", "l.id").
		Limit(limit).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build query find tracked links for check: %w", err)
	}

	rows, err := connection.Query(ctx, sql, args...)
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

func (q *Querier) ensureChatExists(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
) error {
	sql, args, err := q.builder.
		Select("1").
		From("chats").
		Where(sq.Eq{"id": chatID}).
		Limit(1).
		ToSql()
	if err != nil {
		return fmt.Errorf("build query check chat exists chat_id=%d: %w", chatID, err)
	}

	var exists int

	err = connection.QueryRow(ctx, sql, args...).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return appscrapper.ErrChatNotFound
		}

		return fmt.Errorf("check chat exists chat_id=%d: %w", chatID, err)
	}

	return nil
}

func (q *Querier) listChatLinks(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	offset, limit int32,
) ([]ports.LinkRecord, error) {
	builder := q.builder.
		Select(
			"l.id",
			"l.url",
			"l.source",
			"l.last_checked_at",
			"l.last_observed_updated_at",
			`COALESCE(
				array_agg(st.tag ORDER BY st.tag) FILTER (WHERE st.tag IS NOT NULL),
				ARRAY[]::text[]
			) AS tags`,
		).
		From("subscriptions s").
		Join("links l ON l.id = s.link_id").
		LeftJoin("subscription_tags st ON st.chat_id = s.chat_id AND st.link_id = s.link_id").
		Where(sq.Eq{"s.chat_id": chatID}).
		GroupBy("l.id", "l.url", "l.source", "l.last_checked_at", "l.last_observed_updated_at").
		OrderBy("l.id", "l.url")

	builder = applyPagination(builder, offset, limit)

	sql, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build query list links chat_id=%d: %w", chatID, err)
	}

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
