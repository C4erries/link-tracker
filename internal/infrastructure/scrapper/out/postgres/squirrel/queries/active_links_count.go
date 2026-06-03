package queries

import (
	"context"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
)

func (q *Querier) CountActiveLinksBySource(ctx context.Context) (map[domain.LinkSource]int64, error) {
	connection := postgres.GetConnection(ctx, q.db)

	rawSQL, args, err := q.builder.
		Select("source", "COUNT(*) AS cnt").
		From("links").
		GroupBy("source").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build count active links query: %w", err)
	}

	rows, err := connection.Query(ctx, rawSQL, args...)
	if err != nil {
		return nil, fmt.Errorf("count active links by source: %w", err)
	}
	defer rows.Close()

	result := make(map[domain.LinkSource]int64)

	for rows.Next() {
		var (
			source domain.LinkSource
			count  int64
		)

		if err = rows.Scan(&source, &count); err != nil {
			return nil, fmt.Errorf("scan active links count row: %w", err)
		}

		result[source] = count
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active links count rows: %w", err)
	}

	return result, nil
}
