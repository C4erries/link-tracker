package queries

import (
	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Querier struct {
	db      *pgxpool.Pool
	builder sq.StatementBuilderType
}

func NewQuerier(pool *pgxpool.Pool, builder sq.StatementBuilderType) *Querier {
	return &Querier{
		db:      pool,
		builder: builder,
	}
}

func applyPagination(builder sq.SelectBuilder, offset, limit int32) sq.SelectBuilder {
	if offset > 0 {
		builder = builder.Offset(uint64(offset))
	}

	if limit > 0 {
		builder = builder.Limit(uint64(limit))
	}

	return builder
}
