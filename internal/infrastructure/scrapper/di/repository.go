package di

import (
	"context"
	"fmt"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/memory"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
	rawsql "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/sql"
	squirrelrepo "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/squirrel"
)

type scrapperRepository interface {
	appports.Repository
	appports.LinkTagsRepository
	query.LinkTagsQuerier
}

func newRepository(ctx context.Context, cfg *config.Config) (scrapperRepository, app.Transactor, func() error, error) {
	switch cfg.DB.AccessType {
	case config.AccessTypeMemory:
		repository := memory.NewRepository()
		return repository, memory.NewNoopTransactor(), closeToError(repository.Close), nil
	case config.AccessTypeSQL:
		pool, err := postgres.NewPool(ctx, &cfg.DB.Postgres)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("create sql repository dependencies: %w", err)
		}

		return rawsql.NewRepository(pool), postgres.NewTxBeginner(pool), closeToError(pool.Close), nil
	case config.AccessTypeSquirrel:
		pool, err := postgres.NewPool(ctx, &cfg.DB.Postgres)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("create squirrel repository dependencies: %w", err)
		}

		return squirrelrepo.NewRepository(pool), postgres.NewTxBeginner(pool), closeToError(pool.Close), nil
	default:
		return nil, nil, nil, fmt.Errorf("unsupported db access type: %s", cfg.DB.AccessType)
	}
}

func closeToError(closeFn func()) func() error {
	return func() error {
		closeFn()
		return nil
	}
}
