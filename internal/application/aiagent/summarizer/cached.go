package summarizer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
)

type CachedSummarizer struct {
	inner     ports.Summarizer
	cache     ports.SummaryCache
	keyPrefix string
}

func NewCachedSummarizer(inner ports.Summarizer, cache ports.SummaryCache, keyPrefix string) *CachedSummarizer {
	return &CachedSummarizer{
		inner:     inner,
		cache:     cache,
		keyPrefix: keyPrefix,
	}
}

func (s *CachedSummarizer) Summarize(ctx context.Context, text string, threshold int) (string, error) {
	key := s.cacheKey(text)

	if value, ok, err := s.cache.Get(ctx, key); err == nil && ok {
		return value, nil
	}

	result, err := s.inner.Summarize(ctx, text, threshold)
	if err != nil {
		return "", fmt.Errorf("cached summarizer: %w", err)
	}

	_ = s.cache.Put(ctx, key, result)

	return result, nil
}

func (s *CachedSummarizer) cacheKey(text string) string {
	h := sha256.Sum256([]byte(s.keyPrefix + "|" + text))
	return hex.EncodeToString(h[:])
}
