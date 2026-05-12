package outbox

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

var ErrUpdateEventNil = errors.New("update event is nil")

func SendLinkUpdate(
	ctx context.Context,
	db *pgxpool.Pool,
	builder sq.StatementBuilderType,
	update ports.LinkUpdate,
) error {
	updateEvent := contracts.LinkUpdateToEvent(update)
	updateEvent.Normalize()

	if err := updateEvent.Validate(); err != nil {
		return fmt.Errorf("update event validation: %w", err)
	}

	payload, err := json.Marshal(updateEvent)
	if err != nil {
		return fmt.Errorf("update event marshal: %w", err)
	}

	key := strconv.FormatInt(updateEvent.LinkID, 10)

	dedupKey, err := updateEventDedupKey(&updateEvent)
	if err != nil {
		return fmt.Errorf("update event dedup key: %w", err)
	}

	ev := contracts.OutboxEvent{
		ID:           uuid.New(),
		EventType:    contracts.LinkUpdateEventType,
		Payload:      payload,
		PartitionKey: &key,
		DedupKey:     &(dedupKey),
	}

	if err = SendOutboxEvent(ctx, db, builder, &ev); err != nil {
		return fmt.Errorf("send outbox event: %w", err)
	}

	return nil
}

func updateEventDedupKey(updateEvent *contracts.LinkUpdateEvent) (string, error) {
	if updateEvent == nil {
		return "", ErrUpdateEventNil
	}

	dedupSource := fmt.Sprintf("%d:%s", updateEvent.LinkID, updateEvent.Message)
	hash := sha256.Sum256([]byte(dedupSource))

	return fmt.Sprintf("link-update:%d:%x", updateEvent.LinkID, hash[:16]), nil
}
