package summarizer

import (
	"context"
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
)

type Router struct {
	bySource map[string]ports.Summarizer
	fallback ports.Summarizer
}

func NewRouter(bySource map[string]ports.Summarizer, fallback ports.Summarizer) *Router {
	return &Router{
		bySource: bySource,
		fallback: fallback,
	}
}

func (r *Router) Summarize(ctx context.Context, source, text string, threshold int) (string, error) {
	s, ok := r.bySource[source]
	if !ok {
		s = r.fallback
	}

	result, err := s.Summarize(ctx, text, threshold)
	if err != nil {
		return "", fmt.Errorf("summarize (source=%q): %w", source, err)
	}

	return result, nil
}
