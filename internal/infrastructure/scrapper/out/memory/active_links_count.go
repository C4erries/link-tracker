package memory

import (
	"context"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func (r *Repository) CountActiveLinksBySource(_ context.Context) (map[domain.LinkSource]int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[domain.LinkSource]int64)

	for _, link := range r.linksByID {
		result[link.Source]++
	}

	return result, nil
}
