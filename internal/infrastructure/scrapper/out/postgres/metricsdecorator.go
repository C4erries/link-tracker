package postgres

import (
	"context"
	"fmt"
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

func (d *RepositoryDecorator) RegisterChat(ctx context.Context, chatID domain.ChatID) error {
	defer d.observe("register_chat", time.Now())
	if err := d.next.RegisterChat(ctx, chatID); err != nil {
		return fmt.Errorf("register chat: %w", err)
	}
	return nil
}

func (d *RepositoryDecorator) RemoveChat(ctx context.Context, chatID domain.ChatID) error {
	defer d.observe("remove_chat", time.Now())
	if err := d.next.RemoveChat(ctx, chatID); err != nil {
		return fmt.Errorf("remove chat: %w", err)
	}
	return nil
}

func (d *RepositoryDecorator) AddLink(ctx context.Context, chatID domain.ChatID, url string, tags []string) (appports.LinkRecord, error) {
	defer d.observe("add_link", time.Now())
	r, err := d.next.AddLink(ctx, chatID, url, tags)
	if err != nil {
		return appports.LinkRecord{}, fmt.Errorf("add link: %w", err)
	}
	return r, nil
}

func (d *RepositoryDecorator) RemoveLink(ctx context.Context, chatID domain.ChatID, url string) (appports.LinkRecord, error) {
	defer d.observe("remove_link", time.Now())
	r, err := d.next.RemoveLink(ctx, chatID, url)
	if err != nil {
		return appports.LinkRecord{}, fmt.Errorf("remove link: %w", err)
	}
	return r, nil
}

func (d *RepositoryDecorator) FindTrackedLinksForCheck(ctx context.Context, checkedBefore time.Time, limit uint64) ([]domain.TrackedLink, error) {
	defer d.observe("find_tracked_links_for_check", time.Now())
	r, err := d.next.FindTrackedLinksForCheck(ctx, checkedBefore, limit)
	if err != nil {
		return nil, fmt.Errorf("find tracked links for check: %w", err)
	}
	return r, nil
}

func (d *RepositoryDecorator) ListLinks(ctx context.Context, chatID domain.ChatID, offset, limit int32) ([]appports.LinkRecord, error) {
	defer d.observe("list_links", time.Now())
	r, err := d.next.ListLinks(ctx, chatID, offset, limit)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}
	return r, nil
}

func (d *RepositoryDecorator) ListTrackedLinks(ctx context.Context, offset, limit int32) ([]domain.TrackedLink, error) {
	defer d.observe("list_tracked_links", time.Now())
	r, err := d.next.ListTrackedLinks(ctx, offset, limit)
	if err != nil {
		return nil, fmt.Errorf("list tracked links: %w", err)
	}
	return r, nil
}

func (d *RepositoryDecorator) ListSubscriptionsByLinkID(ctx context.Context, linkID domain.LinkID) ([]domain.Subscription, error) {
	defer d.observe("list_subscriptions_by_link_id", time.Now())
	r, err := d.next.ListSubscriptionsByLinkID(ctx, linkID)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions by link id: %w", err)
	}
	return r, nil
}

func (d *RepositoryDecorator) UpdateTrackedLinkCheckState(
	ctx context.Context,
	linkID domain.LinkID,
	lastCheckedAt time.Time,
	lastObservedUpdatedAt time.Time,
) error {
	defer d.observe("update_tracked_link_check_state", time.Now())
	if err := d.next.UpdateTrackedLinkCheckState(ctx, linkID, lastCheckedAt, lastObservedUpdatedAt); err != nil {
		return fmt.Errorf("update tracked link check state: %w", err)
	}
	return nil
}

func (d *RepositoryDecorator) AddLinkTag(ctx context.Context, chatID domain.ChatID, url string, tag string) error {
	defer d.observe("add_link_tag", time.Now())
	if err := d.next.AddLinkTag(ctx, chatID, url, tag); err != nil {
		return fmt.Errorf("add link tag: %w", err)
	}
	return nil
}

func (d *RepositoryDecorator) RemoveLinkTag(ctx context.Context, chatID domain.ChatID, url string, tag string) error {
	defer d.observe("remove_link_tag", time.Now())
	if err := d.next.RemoveLinkTag(ctx, chatID, url, tag); err != nil {
		return fmt.Errorf("remove link tag: %w", err)
	}
	return nil
}

func (d *RepositoryDecorator) ListLinkTags(ctx context.Context, chatID domain.ChatID, url string, offset, limit int32) ([]string, error) {
	defer d.observe("list_link_tags", time.Now())
	r, err := d.next.ListLinkTags(ctx, chatID, url, offset, limit)
	if err != nil {
		return nil, fmt.Errorf("list link tags: %w", err)
	}
	return r, nil
}

func (d *RepositoryDecorator) observe(op string, start time.Time) {
	d.metrics.RequestDurationMs.WithLabelValues("database", op).Observe(
		float64(time.Since(start).Milliseconds()),
	)
}
