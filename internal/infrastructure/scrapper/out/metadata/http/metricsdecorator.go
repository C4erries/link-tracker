package metadatahttp

import (
	"context"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	scrappermetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/metrics"
)

type MetadataFetcherDecorator struct {
	next    *Fetcher
	metrics *scrappermetrics.Metrics
}

func NewMetadataFetcherDecorator(fetcher *Fetcher, m *scrappermetrics.Metrics) *MetadataFetcherDecorator {
	return &MetadataFetcherDecorator{next: fetcher, metrics: m}
}

func (d *MetadataFetcherDecorator) FetchLastUpdatedAt(ctx context.Context, link domain.TrackedLink) (time.Time, error) {
	start := time.Now()
	defer d.observe(link.Source, start)

	return d.next.FetchLastUpdatedAt(ctx, link)
}

func (d *MetadataFetcherDecorator) ObserveChanges(ctx context.Context, link *domain.TrackedLink) (domain.LinkObservation, error) {
	start := time.Now()
	obs, err := d.next.ObserveChanges(ctx, link)
	d.observe(link.Source, start)

	return obs, err
}

func (d *MetadataFetcherDecorator) observe(source domain.LinkSource, start time.Time) {
	d.metrics.RequestDurationMs.
		WithLabelValues("external_source", sourceToDomain(source)).
		Observe(float64(time.Since(start).Milliseconds()))
}

func sourceToDomain(source domain.LinkSource) string {
	switch source {
	case domain.LinkSourceGithubRepo:
		return githubHost
	case domain.LinkSourceStackOverflowQuestion:
		return stackoverflowHost
	case domain.LinkSourceUnknown:
		return "unknown"
	default:
		return "unknown"
	}
}
