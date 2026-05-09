package squirrel

import (
	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5/pgxpool"

	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	appquery "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/squirrel/commands"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/squirrel/queries"
)

type Repository struct {
	*commands.Repository
	*queries.Querier
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	builder := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

	return &Repository{
		Repository: commands.NewRepository(pool, builder),
		Querier:    queries.NewQuerier(pool, builder),
	}
}

var (
	_ appports.Repository         = (*Repository)(nil)
	_ appports.LinkTagsRepository = (*Repository)(nil)
	_ appquery.LinkTagsQuerier    = (*Repository)(nil)
)
