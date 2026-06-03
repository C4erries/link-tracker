package scrapperout

import (
	"context"
	"fmt"
	"time"

	botports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	botquery "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	botmetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/metrics"
)

// GatewayDecorator holds the same underlying scrapper client in two fields;
// the DI layer exposes them as distinct interface types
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

func (d *GatewayDecorator) RegisterChat(ctx context.Context, chatID domain.ChatID) error {
	defer d.observe("register_chat", time.Now())
	if err := d.gateway.RegisterChat(ctx, chatID); err != nil {
		return fmt.Errorf("register chat: %w", err)
	}
	return nil
}

func (d *GatewayDecorator) EnsureChatRegistered(ctx context.Context, chatID domain.ChatID) error {
	defer d.observe("ensure_chat_registered", time.Now())
	if err := d.gateway.EnsureChatRegistered(ctx, chatID); err != nil {
		return fmt.Errorf("ensure chat registered: %w", err)
	}
	return nil
}

func (d *GatewayDecorator) AddLink(ctx context.Context, chatID domain.ChatID, pendingURL string, tags []string) error {
	defer d.observe("add_link", time.Now())
	if err := d.gateway.AddLink(ctx, chatID, pendingURL, tags); err != nil {
		return fmt.Errorf("add link: %w", err)
	}
	return nil
}

func (d *GatewayDecorator) RemoveLink(ctx context.Context, chatID domain.ChatID, url string) error {
	defer d.observe("remove_link", time.Now())
	if err := d.gateway.RemoveLink(ctx, chatID, url); err != nil {
		return fmt.Errorf("remove link: %w", err)
	}
	return nil
}

func (d *GatewayDecorator) ListTrackedLinks(ctx context.Context, chatID domain.ChatID, tag *string) (botquery.ListTrackedLinksResult, error) {
	defer d.observe("list_tracked_links", time.Now())
	result, err := d.querier.ListTrackedLinks(ctx, chatID, tag)
	if err != nil {
		return botquery.ListTrackedLinksResult{}, fmt.Errorf("list tracked links: %w", err)
	}
	return result, nil
}

func (d *GatewayDecorator) observe(op string, start time.Time) {
	d.metrics.CommandDurationMs.
		WithLabelValues("scrapper_sync_api", op).
		Observe(float64(time.Since(start).Milliseconds()))
}
