package commands

import (
	"context"
	"fmt"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/squirrel/commands/outbox"
)

func (r *Repository) ReservePending(
	ctx context.Context,
	limit uint64,
	reserveTTL time.Duration,
) ([]*contracts.OutboxEvent, error) {
	events, err := outbox.ReservePending(ctx, r.db, limit, reserveTTL)
	if err != nil {
		return nil, fmt.Errorf("reserve pending outbox events: %w", err)
	}

	return events, nil
}

func (r *Repository) MarkSent(ctx context.Context, events []*contracts.OutboxEvent) error {
	if err := outbox.MarkSent(ctx, r.db, r.builder, events); err != nil {
		return fmt.Errorf("mark sent outbox events: %w", err)
	}

	return nil
}

func (r *Repository) MarkRetry(ctx context.Context, events []*contracts.OutboxEvent, lastErr error) error {
	if err := outbox.MarkRetry(ctx, r.db, events, lastErr); err != nil {
		return fmt.Errorf("mark retry outbox events: %w", err)
	}

	return nil
}

func (r *Repository) MarkFailed(ctx context.Context, events []*contracts.OutboxEvent, lastErr error) error {
	if err := outbox.MarkFailed(ctx, r.db, events, lastErr); err != nil {
		return fmt.Errorf("mark failed outbox events: %w", err)
	}

	return nil
}
