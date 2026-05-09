package commands

import (
	"context"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/squirrel/commands/outbox"
)

func (r *Repository) SendLinkUpdate(ctx context.Context, update ports.LinkUpdate) error {
	if err := outbox.SendLinkUpdate(ctx, r.db, r.builder, update); err != nil {
		return fmt.Errorf("send link update via outbox: %w", err)
	}

	return nil
}
