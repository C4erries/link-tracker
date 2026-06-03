package metadatahttp

import (
	"context"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	scrappermetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/metrics"
)

type fetcherIface interface {
	FetchLastUpdatedAt(ctx context.Context, link domain.TrackedLink) (time.Time, error)
	ObserveChanges(ctx context.Context, link *domain.TrackedLink) (domain.LinkObservation, error)
}

type MetadataFetcherDecorator struct {
	next    fetcherIface
	metrics *scrappermetrics.Metrics
}

func NewMetadataFetcherDecorator(fetcher fetcherIface, m *scrappermetrics.Metrics) *MetadataFetcherDecorator {
	return &MetadataFetcherDecorator{next: fetcher, metrics: m}
}

func (d *MetadataFetcherDecorator) FetchLastUpdatedAt(ctx context.Context, link domain.TrackedLink) (time.Time, error) {
	start := time.Now()
	defer d.observe(link.Source, start)

	return d.next.FetchLastUpdatedAt(ctx, link)
}

func (d *MetadataFetcherDecorator) ObserveChanges(ctx context.Context, link *domain.TrackedLink) (domain.LinkObservation, error) {
	if link == nil {
		return d.next.ObserveChanges(ctx, link)
	}

	start := time.Now()
	defer d.observe(link.Source, start)

	return d.next.ObserveChanges(ctx, link)
}

func (d *MetadataFetcherDecorator) observe(source domain.LinkSource, start time.Time) {
	d.metrics.RequestDurationMs.
		WithLabelValues("external_source", sourceToDomain(source)).
		Observe(float64(time.Since(start).Milliseconds()))
}

func sourceToDomain(source domain.LinkSource) string {
	switch source {
	case domain.LinkSourceGithubRepo:
		return "github.com"
	case domain.LinkSourceStackOverflowQuestion:
		return "stackoverflow.com"
	default:
		return "unknown"
	}
}
