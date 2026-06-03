package scrappermetrics

import (
	"context"
	"log/slog"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

// ActiveLinksCounter is an optional capability that repositories may implement
type ActiveLinksCounter interface {
	CountActiveLinksBySource(ctx context.Context) (map[domain.LinkSource]int64, error)
}

func NewGaugeUpdaterRunFunc(
	counter ActiveLinksCounter,
	m *Metrics,
	interval time.Duration,
	logger *slog.Logger,
) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		update(ctx, counter, m, logger)

		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
				update(ctx, counter, m, logger)
			}
		}
	}
}

func update(ctx context.Context, counter ActiveLinksCounter, m *Metrics, logger *slog.Logger) {
	counts, err := counter.CountActiveLinksBySource(ctx)
	if err != nil {
		logger.Warn("links_on_track_total update failed", slog.String("error", err.Error()))
		return
	}

	totals := make(map[string]int64)
	for source, cnt := range counts {
		totals[sourceToLabel(source)] += cnt
	}

	for label, cnt := range totals {
		m.LinksOnTrack.WithLabelValues(label).Set(float64(cnt))
	}
}

func sourceToLabel(source domain.LinkSource) string {
	switch source {
	case domain.LinkSourceGithubRepo:
		return "github"
	case domain.LinkSourceStackOverflowQuestion:
		return "stackoverflow"
	case domain.LinkSourceUnknown:
		return "unknown"
	default:
		return "unknown"
	}
}
