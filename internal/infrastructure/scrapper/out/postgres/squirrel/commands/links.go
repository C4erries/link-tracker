package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/pgerr"
)

func (r *Repository) AddLink(ctx context.Context, chatID domain.ChatID, url string, tags []string) (ports.LinkRecord, error) {
	linkURL, source, normalizedTags, err := prepareAddLink(url, tags)
	if err != nil {
		return ports.LinkRecord{}, err
	}

	return r.addLinkTx(ctx, chatID, linkURL, source, normalizedTags)
}

func (r *Repository) RemoveLink(ctx context.Context, chatID domain.ChatID, url string) (ports.LinkRecord, error) {
	linkURL := strings.TrimSpace(url)

	return r.removeLinkTx(ctx, chatID, linkURL)
}

func (r *Repository) UpdateTrackedLinkCheckState(
	ctx context.Context,
	linkID domain.LinkID,
	lastCheckedAt time.Time,
	lastObservedUpdatedAt time.Time,
) error {
	connection := postgres.GetConnection(ctx, r.db)

	sql, args, err := r.builder.
		Update("links").
		Set("last_checked_at", lastCheckedAt.UTC()).
		Set("last_observed_updated_at", lastObservedUpdatedAt.UTC()).
		Where(sq.Eq{"id": linkID}).
		ToSql()
	if err != nil {
		return fmt.Errorf("build query update tracked link check state link_id=%d: %w", linkID, err)
	}

	commandTag, err := connection.Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("update tracked link check state link_id=%d: %w", linkID, err)
	}

	if commandTag.RowsAffected() == 0 {
		return appscrapper.ErrLinkNotFound
	}

	return nil
}

func (r *Repository) ensureChatExists(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
) error {
	sql, args, err := r.builder.
		Select("1").
		From("chats").
		Where(sq.Eq{"id": chatID}).
		Limit(1).
		ToSql()
	if err != nil {
		return fmt.Errorf("build query check chat exists chat_id=%d: %w", chatID, err)
	}

	var exists int

	err = connection.QueryRow(ctx, sql, args...).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return appscrapper.ErrChatNotFound
		}

		return fmt.Errorf("check chat exists chat_id=%d: %w", chatID, err)
	}

	return nil
}

func (r *Repository) getTrackedLinkByURL(
	ctx context.Context,
	connection postgres.Connection,
	linkURL string,
) (domain.TrackedLink, error) {
	var (
		trackedLink           domain.TrackedLink
		lastCheckedAt         pgtype.Timestamptz
		lastObservedUpdatedAt pgtype.Timestamptz
	)

	sql, args, err := r.builder.
		Select("id", "url", "source", "last_checked_at", "last_observed_updated_at").
		From("links").
		Where(sq.Eq{"url": linkURL}).
		ToSql()
	if err != nil {
		return domain.TrackedLink{}, fmt.Errorf("build query select link url=%q: %w", linkURL, err)
	}

	err = connection.QueryRow(ctx, sql, args...).Scan(
		&trackedLink.ID,
		&trackedLink.URL,
		&trackedLink.Source,
		&lastCheckedAt,
		&lastObservedUpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.TrackedLink{}, appscrapper.ErrLinkNotFound
		}

		return domain.TrackedLink{}, fmt.Errorf("select link url=%q: %w", linkURL, err)
	}

	if lastCheckedAt.Valid {
		trackedLink.LastCheckedAt = lastCheckedAt.Time.UTC()
	}

	if lastObservedUpdatedAt.Valid {
		trackedLink.LastObservedUpdatedAt = lastObservedUpdatedAt.Time.UTC()
	}

	return trackedLink, nil
}

func (r *Repository) subscriptionExists(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) (bool, error) {
	sql, args, err := r.builder.
		Select("1").
		From("subscriptions").
		Where(sq.Eq{
			"chat_id": chatID,
			"link_id": linkID,
		}).
		Limit(1).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build query check subscription exists chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	var exists int

	err = connection.QueryRow(ctx, sql, args...).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}

		return false, fmt.Errorf("check subscription exists chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	return true, nil
}

func (r *Repository) listSubscriptionTags(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) ([]string, error) {
	sql, args, err := r.builder.
		Select("tag").
		From("subscription_tags").
		Where(sq.Eq{
			"chat_id": chatID,
			"link_id": linkID,
		}).
		OrderBy("tag").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build query list subscription tags chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	rows, err := connection.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list subscription tags chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}
	defer rows.Close()

	var tags []string

	for rows.Next() {
		var tag string
		if err = rows.Scan(&tag); err != nil {
			return nil, fmt.Errorf("scan subscription tag chat_id=%d link_id=%d: %w", chatID, linkID, err)
		}

		tags = append(tags, tag)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscription tags chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	return tags, nil
}

func prepareAddLink(url string, tags []string) (string, domain.LinkSource, []string, error) {
	linkURL := strings.TrimSpace(url)

	source := domain.DetectLinkSource(linkURL)
	if source == domain.LinkSourceUnknown {
		return "", domain.LinkSourceUnknown, nil, appscrapper.ErrLinkUnsupportedSource
	}

	return linkURL, source, uniqueTags(tags), nil
}

func (r *Repository) addLinkTx(
	ctx context.Context,
	chatID domain.ChatID,
	linkURL string,
	source domain.LinkSource,
	tags []string,
) (ports.LinkRecord, error) {
	tx := postgres.NewTxBeginner(r.db)

	var record ports.LinkRecord

	err := tx.WithTx(ctx, func(ctx context.Context) error {
		connection := postgres.GetConnection(ctx, r.db)

		var addErr error

		record, addErr = r.addLinkRecord(ctx, connection, chatID, linkURL, source, tags)

		return addErr
	})
	if err != nil {
		return ports.LinkRecord{}, fmt.Errorf("add link tx: %w", err)
	}

	return record, nil
}

func (r *Repository) addLinkRecord(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkURL string,
	source domain.LinkSource,
	tags []string,
) (ports.LinkRecord, error) {
	if err := r.upsertTrackedLink(ctx, connection, linkURL, source); err != nil {
		return ports.LinkRecord{}, err
	}

	trackedLink, err := r.getTrackedLinkByURL(ctx, connection, linkURL)
	if err != nil {
		return ports.LinkRecord{}, err
	}

	if err = r.createSubscription(ctx, connection, chatID, trackedLink.ID, tags); err != nil {
		return ports.LinkRecord{}, err
	}

	return ports.NewLinkRecord(&trackedLink, domain.Subscription{
		ChatID: chatID,
		LinkID: trackedLink.ID,
		Tags:   tags,
	}), nil
}

func (r *Repository) upsertTrackedLink(
	ctx context.Context,
	connection postgres.Connection,
	linkURL string,
	source domain.LinkSource,
) error {
	sql, args, err := r.builder.
		Insert("links").
		Columns("url", "source", "last_observed_updated_at").
		Values(linkURL, source, sq.Expr("NOW()")).
		Suffix("ON CONFLICT (url) DO NOTHING").
		ToSql()
	if err != nil {
		return fmt.Errorf("build query insert link url=%q: %w", linkURL, err)
	}

	_, err = connection.Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("insert link url=%q: %w", linkURL, err)
	}

	return nil
}

func (r *Repository) createSubscription(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
	tags []string,
) error {
	if err := r.insertSubscription(ctx, connection, chatID, linkID); err != nil {
		return err
	}

	return r.insertSubscriptionTags(ctx, connection, chatID, linkID, tags)
}

func (r *Repository) insertSubscription(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) error {
	sql, args, err := r.builder.
		Insert("subscriptions").
		Columns("chat_id", "link_id").
		Values(chatID, linkID).
		ToSql()
	if err != nil {
		return fmt.Errorf("build query insert subscription chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	_, err = connection.Exec(ctx, sql, args...)
	if err != nil {
		switch {
		case pgerr.IsUniqueViolation(err):
			return appscrapper.ErrLinkAlreadyExists
		case pgerr.IsForeignKeyViolation(err):
			return appscrapper.ErrChatNotFound
		default:
			return fmt.Errorf("insert subscription chat_id=%d link_id=%d: %w", chatID, linkID, err)
		}
	}

	return nil
}

func (r *Repository) insertSubscriptionTags(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
	tags []string,
) error {
	for _, tag := range tags {
		sql, args, err := r.builder.
			Insert("subscription_tags").
			Columns("chat_id", "link_id", "tag").
			Values(chatID, linkID, tag).
			ToSql()
		if err != nil {
			return fmt.Errorf("build query insert subscription tag chat_id=%d link_id=%d tag=%q: %w", chatID, linkID, tag, err)
		}

		_, err = connection.Exec(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("insert subscription tag chat_id=%d link_id=%d tag=%q: %w", chatID, linkID, tag, err)
		}
	}

	return nil
}

func (r *Repository) removeLinkTx(
	ctx context.Context,
	chatID domain.ChatID,
	linkURL string,
) (ports.LinkRecord, error) {
	tx := postgres.NewTxBeginner(r.db)

	var record ports.LinkRecord

	err := tx.WithTx(ctx, func(ctx context.Context) error {
		connection := postgres.GetConnection(ctx, r.db)

		var removeErr error

		record, removeErr = r.removeLinkRecord(ctx, connection, chatID, linkURL)

		return removeErr
	})
	if err != nil {
		return ports.LinkRecord{}, fmt.Errorf("remove link tx: %w", err)
	}

	return record, nil
}

func (r *Repository) removeLinkRecord(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkURL string,
) (ports.LinkRecord, error) {
	if err := r.ensureChatExists(ctx, connection, chatID); err != nil {
		return ports.LinkRecord{}, err
	}

	trackedLink, err := r.getTrackedLinkByURL(ctx, connection, linkURL)
	if err != nil {
		return ports.LinkRecord{}, err
	}

	tags, err := r.getSubscriptionTagsForRemoval(ctx, connection, chatID, trackedLink.ID)
	if err != nil {
		return ports.LinkRecord{}, err
	}

	if err = r.deleteSubscription(ctx, connection, chatID, trackedLink.ID); err != nil {
		return ports.LinkRecord{}, err
	}

	if err = r.deleteOrphanTrackedLink(ctx, connection, trackedLink.ID); err != nil {
		return ports.LinkRecord{}, err
	}

	return ports.NewLinkRecord(&trackedLink, domain.Subscription{
		ChatID: chatID,
		LinkID: trackedLink.ID,
		Tags:   tags,
	}), nil
}

func (r *Repository) getSubscriptionTagsForRemoval(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) ([]string, error) {
	exists, err := r.subscriptionExists(ctx, connection, chatID, linkID)
	if err != nil {
		return nil, err
	}

	if !exists {
		return nil, appscrapper.ErrLinkNotFound
	}

	return r.listSubscriptionTags(ctx, connection, chatID, linkID)
}

func (r *Repository) deleteSubscription(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) error {
	sql, args, err := r.builder.
		Delete("subscriptions").
		Where(sq.Eq{
			"chat_id": chatID,
			"link_id": linkID,
		}).
		ToSql()
	if err != nil {
		return fmt.Errorf("build query delete subscription chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	commandTag, err := connection.Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("delete subscription chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	if commandTag.RowsAffected() == 0 {
		return appscrapper.ErrLinkNotFound
	}

	return nil
}

func (r *Repository) deleteOrphanTrackedLink(
	ctx context.Context,
	connection postgres.Connection,
	linkID domain.LinkID,
) error {
	sql, args, err := r.builder.
		Delete("links").
		Where(sq.Eq{"id": linkID}).
		Where(sq.Expr("NOT EXISTS (SELECT 1 FROM subscriptions WHERE link_id = ?)", linkID)).
		ToSql()
	if err != nil {
		return fmt.Errorf("build query delete orphan link link_id=%d: %w", linkID, err)
	}

	_, err = connection.Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("delete orphan link link_id=%d: %w", linkID, err)
	}

	return nil
}
