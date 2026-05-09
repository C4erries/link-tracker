package commands

import (
	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db      *pgxpool.Pool
	builder sq.StatementBuilderType
}

func NewRepository(pool *pgxpool.Pool, builder sq.StatementBuilderType) *Repository {
	return &Repository{
		db:      pool,
		builder: builder,
	}
}
