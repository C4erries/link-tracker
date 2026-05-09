package rawsql

import (
	"github.com/jackc/pgx/v5/pgxpool"

	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	appquery "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/sql/commands"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/sql/queries"
)

type Repository struct {
	*commands.Repository
	*queries.Querier
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		Repository: commands.NewRepository(pool),
		Querier:    queries.NewQuerier(pool),
	}
}

var (
	_ appports.Repository         = (*Repository)(nil)
	_ appports.LinkTagsRepository = (*Repository)(nil)
	_ appquery.LinkTagsQuerier    = (*Repository)(nil)
)
