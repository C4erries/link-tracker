package queries

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Querier struct {
	db *pgxpool.Pool
}

func NewQuerier(pool *pgxpool.Pool) *Querier {
	return &Querier{
		db: pool,
	}
}

func withPagination(query string, args []any, offset, limit int32) (string, []any) {
	if limit > 0 {
		args = append(args, limit)
		query += fmt.Sprintf(" LIMIT $%d", len(args))
	}

	if offset > 0 {
		args = append(args, offset)
		query += fmt.Sprintf(" OFFSET $%d", len(args))
	}

	return query, args
}
