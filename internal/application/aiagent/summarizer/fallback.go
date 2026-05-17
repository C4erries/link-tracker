package summarizer

import (
	"context"
	"log/slog"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	domainsummarizer "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/summarizer"
)

type PassthroughFallbackSummarizer struct {
	inner      ports.Summarizer
	logger     *slog.Logger
	onFallback func()
}

func NewPassthroughFallbackSummarizer(inner ports.Summarizer, logger *slog.Logger, onFallback func()) *PassthroughFallbackSummarizer {
	return &PassthroughFallbackSummarizer{
		inner:      inner,
		logger:     logger,
		onFallback: onFallback,
	}
}

func (s *PassthroughFallbackSummarizer) Summarize(ctx context.Context, text string, threshold int) (string, error) {
	result, err := s.inner.Summarize(ctx, text, threshold)
	if err == nil {
		return result, nil
	}

	s.logger.WarnContext(ctx, "summarizer failed, falling back to truncate", slog.Any("error", err))
	if s.onFallback != nil {
		s.onFallback()
	}

	return domainsummarizer.Truncate(text, threshold), nil
}
