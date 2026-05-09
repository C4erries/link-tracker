package outbox

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
)

func ReservePending(
	ctx context.Context,
	db *pgxpool.Pool,
	limit uint64,
	reserveTTL time.Duration,
) ([]*contracts.OutboxEvent, error) {
	connection := postgres.GetConnection(ctx, db)

	rows, err := connection.Query(ctx, `
WITH reserved AS (
    SELECT id
    FROM outbox_events
    WHERE status = $1
      AND (reserved_to IS NULL OR reserved_to <= now())
    ORDER BY created_at
    FOR UPDATE SKIP LOCKED
    LIMIT $2
)
UPDATE outbox_events AS event
SET reserved_to = now() + ($3::bigint * interval '1 microsecond')
FROM reserved
WHERE event.id = reserved.id
RETURNING
    event.id,
    event.event_type,
    event.payload,
    event.headers,
    event.attempts,
    event.dedup_key,
    event.partition_key
`,
		string(outboxStatusPending),
		limit,
		durationMicroseconds(reserveTTL),
	)
	if err != nil {
		return nil, fmt.Errorf("reserve pending outbox events: %w", err)
	}
	defer rows.Close()

	events := make([]*contracts.OutboxEvent, 0)

	for rows.Next() {
		event, scanErr := scanReservedOutboxEvent(rows)
		if scanErr != nil {
			return nil, scanErr
		}

		events = append(events, event)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reserved outbox events: %w", err)
	}

	return events, nil
}

func MarkSent(
	ctx context.Context,
	db *pgxpool.Pool,
	builder sq.StatementBuilderType,
	events []*contracts.OutboxEvent,
) error {
	if len(events) == 0 {
		return nil
	}

	sqlQuery, args, err := builder.
		Update("outbox_events").
		Set("status", string(outboxStatusSent)).
		Set("reserved_to", nil).
		Set("last_error", nil).
		Where(sq.Eq{"id": eventIDs(events)}).
		ToSql()
	if err != nil {
		return fmt.Errorf("build query mark outbox events sent: %w", err)
	}

	connection := postgres.GetConnection(ctx, db)
	if _, err = connection.Exec(ctx, sqlQuery, args...); err != nil {
		return fmt.Errorf("mark outbox events sent: %w", err)
	}

	return nil
}

func MarkRetry(ctx context.Context, db *pgxpool.Pool, events []*contracts.OutboxEvent, lastErr error) error {
	return markEventsWithAttempts(ctx, db, events, outboxStatusPending, lastErr, false)
}

func MarkFailed(ctx context.Context, db *pgxpool.Pool, events []*contracts.OutboxEvent, lastErr error) error {
	return markEventsWithAttempts(ctx, db, events, outboxStatusFailed, lastErr, true)
}
