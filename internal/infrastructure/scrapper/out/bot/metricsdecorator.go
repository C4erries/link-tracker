package botout

import (
	"context"
	"fmt"
	"time"

	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	scrappermetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/metrics"
)

type SenderDecorator struct {
	next      appports.LinkUpdateSender
	metrics   *scrappermetrics.Metrics
	scope     string
	scopeType string
}

func NewSenderDecorator(next appports.LinkUpdateSender, m *scrappermetrics.Metrics, scope, scopeType string) *SenderDecorator {
	return &SenderDecorator{
		next:      next,
		metrics:   m,
		scope:     scope,
		scopeType: scopeType,
	}
}

func (d *SenderDecorator) SendLinkUpdate(ctx context.Context, update appports.LinkUpdate) error {
	start := time.Now()
	err := d.next.SendLinkUpdate(ctx, update)
	d.metrics.RequestDurationMs.
		WithLabelValues(d.scope, d.scopeType).
		Observe(float64(time.Since(start).Milliseconds()))
	if err != nil {
		return fmt.Errorf("send link update: %w", err)
	}
	return nil
}
