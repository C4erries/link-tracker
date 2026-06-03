package scrapperout

import (
	"context"
	"time"

	botports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	botquery "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	botmetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/metrics"
)

// Both gateway and querier fields hold the same underlying concrete object;
// they are separated because the DI layer exposes them as distinct interface types
type GatewayDecorator struct {
	gateway botports.ScrapperGateway
	querier botquery.TrackedLinksQueryGateway
	metrics *botmetrics.Metrics
}

func NewGatewayDecorator(
	gateway botports.ScrapperGateway,
	querier botquery.TrackedLinksQueryGateway,
	m *botmetrics.Metrics,
) *GatewayDecorator {
	return &GatewayDecorator{gateway: gateway, querier: querier, metrics: m}
}

func (d *GatewayDecorator) observe(op string, start time.Time) {
	d.metrics.CommandDurationMs.
		WithLabelValues("scrapper_sync_api", op).
		Observe(float64(time.Since(start).Milliseconds()))
}

func (d *GatewayDecorator) RegisterChat(ctx context.Context, chatID domain.ChatID) error {
	defer d.observe("register_chat", time.Now())
	return d.gateway.RegisterChat(ctx, chatID)
}

func (d *GatewayDecorator) EnsureChatRegistered(ctx context.Context, chatID domain.ChatID) error {
	defer d.observe("ensure_chat_registered", time.Now())
	return d.gateway.EnsureChatRegistered(ctx, chatID)
}

func (d *GatewayDecorator) AddLink(ctx context.Context, chatID domain.ChatID, pendingURL string, tags []string) error {
	defer d.observe("add_link", time.Now())
	return d.gateway.AddLink(ctx, chatID, pendingURL, tags)
}

func (d *GatewayDecorator) RemoveLink(ctx context.Context, chatID domain.ChatID, url string) error {
	defer d.observe("remove_link", time.Now())
	return d.gateway.RemoveLink(ctx, chatID, url)
}

func (d *GatewayDecorator) ListTrackedLinks(ctx context.Context, chatID domain.ChatID, tag *string) (botquery.ListTrackedLinksResult, error) {
	defer d.observe("list_tracked_links", time.Now())
	return d.querier.ListTrackedLinks(ctx, chatID, tag)
}
