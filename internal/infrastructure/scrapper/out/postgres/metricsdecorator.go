package postgres

import (
	"context"
	"time"

	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	scrappermetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/metrics"
)

// Repository is the union of all repository interfaces expected by the scrapper DI container
type Repository interface {
	appports.Repository
	appports.LinkTagsRepository
	ListLinkTags(ctx context.Context, chatID domain.ChatID, url string, offset, limit int32) ([]string, error)
}

type RepositoryDecorator struct {
	next    Repository
	metrics *scrappermetrics.Metrics
}

func NewRepositoryDecorator(repo Repository, m *scrappermetrics.Metrics) *RepositoryDecorator {
	return &RepositoryDecorator{next: repo, metrics: m}
}

func (d *RepositoryDecorator) observe(op string, start time.Time) {
	d.metrics.RequestDurationMs.WithLabelValues("database", op).Observe(
		float64(time.Since(start).Milliseconds()),
	)
}

func (d *RepositoryDecorator) RegisterChat(ctx context.Context, chatID domain.ChatID) error {
	defer d.observe("register_chat", time.Now())
	return d.next.RegisterChat(ctx, chatID)
}

func (d *RepositoryDecorator) RemoveChat(ctx context.Context, chatID domain.ChatID) error {
	defer d.observe("remove_chat", time.Now())
	return d.next.RemoveChat(ctx, chatID)
}

func (d *RepositoryDecorator) AddLink(ctx context.Context, chatID domain.ChatID, url string, tags []string) (appports.LinkRecord, error) {
	defer d.observe("add_link", time.Now())
	return d.next.AddLink(ctx, chatID, url, tags)
}

func (d *RepositoryDecorator) RemoveLink(ctx context.Context, chatID domain.ChatID, url string) (appports.LinkRecord, error) {
	defer d.observe("remove_link", time.Now())
	return d.next.RemoveLink(ctx, chatID, url)
}

func (d *RepositoryDecorator) FindTrackedLinksForCheck(ctx context.Context, checkedBefore time.Time, limit uint64) ([]domain.TrackedLink, error) {
	defer d.observe("find_tracked_links_for_check", time.Now())
	return d.next.FindTrackedLinksForCheck(ctx, checkedBefore, limit)
}

func (d *RepositoryDecorator) ListLinks(ctx context.Context, chatID domain.ChatID, offset, limit int32) ([]appports.LinkRecord, error) {
	defer d.observe("list_links", time.Now())
	return d.next.ListLinks(ctx, chatID, offset, limit)
}

func (d *RepositoryDecorator) ListTrackedLinks(ctx context.Context, offset, limit int32) ([]domain.TrackedLink, error) {
	defer d.observe("list_tracked_links", time.Now())
	return d.next.ListTrackedLinks(ctx, offset, limit)
}

func (d *RepositoryDecorator) ListSubscriptionsByLinkID(ctx context.Context, linkID domain.LinkID) ([]domain.Subscription, error) {
	defer d.observe("list_subscriptions_by_link_id", time.Now())
	return d.next.ListSubscriptionsByLinkID(ctx, linkID)
}

func (d *RepositoryDecorator) UpdateTrackedLinkCheckState(
	ctx context.Context,
	linkID domain.LinkID,
	lastCheckedAt time.Time,
	lastObservedUpdatedAt time.Time,
) error {
	defer d.observe("update_tracked_link_check_state", time.Now())
	return d.next.UpdateTrackedLinkCheckState(ctx, linkID, lastCheckedAt, lastObservedUpdatedAt)
}

func (d *RepositoryDecorator) AddLinkTag(ctx context.Context, chatID domain.ChatID, url string, tag string) error {
	defer d.observe("add_link_tag", time.Now())
	return d.next.AddLinkTag(ctx, chatID, url, tag)
}

func (d *RepositoryDecorator) RemoveLinkTag(ctx context.Context, chatID domain.ChatID, url string, tag string) error {
	defer d.observe("remove_link_tag", time.Now())
	return d.next.RemoveLinkTag(ctx, chatID, url, tag)
}

func (d *RepositoryDecorator) ListLinkTags(ctx context.Context, chatID domain.ChatID, url string, offset, limit int32) ([]string, error) {
	defer d.observe("list_link_tags", time.Now())
	return d.next.ListLinkTags(ctx, chatID, url, offset, limit)
}
