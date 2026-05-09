package outbox

import (
	"context"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
)

func SendOutboxEvent(
	ctx context.Context,
	db *pgxpool.Pool,
	builder sq.StatementBuilderType,
	ev *contracts.OutboxEvent,
) error {
	dto := newPendingOutboxEvent(ev)
	if err := dto.validate(); err != nil {
		return fmt.Errorf("validate outbox event: %w", err)
	}

	connection := postgres.GetConnection(ctx, db)

	columns := []string{"id", "event_type", "payload", "status", "dedup_key", "partition_key"}
	values := []any{
		dto.ID,
		dto.EventType.String(),
		sq.Expr("?::jsonb", string(dto.Payload)),
		string(dto.Status),
		dto.DedupKey,
		dto.PartitionKey,
	}

	if len(dto.Headers) > 0 {
		columns = append(columns, "headers")
		values = append(values, sq.Expr("?::jsonb", string(dto.Headers)))
	}

	sql, args, err := builder.
		Insert("outbox_events").
		Columns(columns...).
		Values(values...).
		Suffix("ON CONFLICT (dedup_key) WHERE dedup_key IS NOT NULL DO NOTHING").
		ToSql()
	if err != nil {
		return fmt.Errorf("build query send outbox event, event_type=%s: %w", dto.EventType, err)
	}

	if _, err = connection.Exec(ctx, sql, args...); err != nil {
		return fmt.Errorf("send outbox event event_type=%s: %w", dto.EventType, err)
	}

	return nil
}

func scanReservedOutboxEvent(rows interface{ Scan(dest ...any) error }) (*contracts.OutboxEvent, error) {
	var (
		event        contracts.OutboxEvent
		eventType    string
		dedupKey     *string
		partitionKey *string
	)

	if err := rows.Scan(
		&event.ID,
		&eventType,
		&event.Payload,
		&event.Headers,
		&event.Attempts,
		&dedupKey,
		&partitionKey,
	); err != nil {
		return nil, fmt.Errorf("scan reserved outbox event: %w", err)
	}

	event.EventType = contracts.EventType(eventType)
	event.DedupKey = dedupKey
	event.PartitionKey = partitionKey

	return &event, nil
}

func markEventsWithAttempts(
	ctx context.Context,
	db *pgxpool.Pool,
	events []*contracts.OutboxEvent,
	status outboxStatus,
	lastErr error,
	releaseReservation bool,
) error {
	if len(events) == 0 {
		return nil
	}

	valuesSQL, args := eventAttemptsValues(events)

	var lastError any
	if lastErr != nil {
		lastError = lastErr.Error()
	}

	args = append([]any{string(status), lastError}, args...)

	reservedToSQL := ""
	if releaseReservation {
		reservedToSQL = ", reserved_to = NULL"
	}

	sqlQuery := fmt.Sprintf(`
UPDATE outbox_events AS event
SET status = $1,
    attempts = attempt_values.attempts,
    last_error = $2%s
FROM (VALUES %s) AS attempt_values(id, attempts)
WHERE event.id = attempt_values.id
`, reservedToSQL, valuesSQL)

	connection := postgres.GetConnection(ctx, db)
	if _, err := connection.Exec(ctx, sqlQuery, args...); err != nil {
		return fmt.Errorf("mark outbox events status=%s: %w", status, err)
	}

	return nil
}

const (
	eventAttemptsArgsPerEvent     = 2
	eventAttemptsFirstArgPlaceIdx = 3
)

func eventAttemptsValues(events []*contracts.OutboxEvent) (string, []any) {
	values := make([]string, 0, len(events))
	args := make([]any, 0, len(events)*eventAttemptsArgsPerEvent)

	for i, event := range events {
		idPlaceholder := eventAttemptsFirstArgPlaceIdx + i*eventAttemptsArgsPerEvent
		attemptsPlaceholder := idPlaceholder + 1
		values = append(values, fmt.Sprintf("($%d::uuid, $%d::int)", idPlaceholder, attemptsPlaceholder))
		args = append(args, event.ID, event.Attempts)
	}

	return strings.Join(values, ", "), args
}

func eventIDs(events []*contracts.OutboxEvent) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.ID)
	}

	return ids
}

func durationMicroseconds(duration time.Duration) int64 {
	microseconds := duration.Microseconds()
	if microseconds <= 0 {
		return 1
	}

	return microseconds
}
