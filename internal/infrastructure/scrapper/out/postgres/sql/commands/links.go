package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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

	commandTag, err := connection.Exec(
		ctx,
		`
			UPDATE links
			SET last_checked_at = $2, last_observed_updated_at = $3
			WHERE id = $1
		`,
		linkID,
		lastCheckedAt.UTC(),
		lastObservedUpdatedAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("update tracked link check state link_id=%d: %w", linkID, err)
	}

	if commandTag.RowsAffected() == 0 {
		return appscrapper.ErrLinkNotFound
	}

	return nil
}

func ensureChatExists(ctx context.Context, connection postgres.Connection, chatID domain.ChatID) error {
	var exists bool

	err := connection.QueryRow(
		ctx,
		`
			SELECT EXISTS (
				SELECT 1
				FROM chats
				WHERE id = $1
			)
		`,
		chatID,
	).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check chat exists chat_id=%d: %w", chatID, err)
	}

	if !exists {
		return appscrapper.ErrChatNotFound
	}

	return nil
}

func getTrackedLinkByURL(ctx context.Context, connection postgres.Connection, linkURL string) (domain.TrackedLink, error) {
	var (
		trackedLink           domain.TrackedLink
		lastCheckedAt         pgtype.Timestamptz
		lastObservedUpdatedAt pgtype.Timestamptz
	)

	err := connection.QueryRow(
		ctx,
		`
			SELECT id, url, source, last_checked_at, last_observed_updated_at
			FROM links
			WHERE url = $1
		`,
		linkURL,
	).Scan(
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

func subscriptionExists(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) (bool, error) {
	var exists bool

	err := connection.QueryRow(
		ctx,
		`
			SELECT EXISTS (
				SELECT 1
				FROM subscriptions
				WHERE chat_id = $1 AND link_id = $2
			)
		`,
		chatID,
		linkID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check subscription exists chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	return exists, nil
}

func listSubscriptionTags(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) ([]string, error) {
	rows, err := connection.Query(
		ctx,
		`
			SELECT tag
			FROM subscription_tags
			WHERE chat_id = $1 AND link_id = $2
			ORDER BY tag
		`,
		chatID,
		linkID,
	)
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

		record, addErr = addLinkRecord(ctx, connection, chatID, linkURL, source, tags)

		return addErr
	})
	if err != nil {
		return ports.LinkRecord{}, fmt.Errorf("add link tx: %w", err)
	}

	return record, nil
}

func addLinkRecord(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkURL string,
	source domain.LinkSource,
	tags []string,
) (ports.LinkRecord, error) {
	if err := upsertTrackedLink(ctx, connection, linkURL, source); err != nil {
		return ports.LinkRecord{}, err
	}

	trackedLink, err := getTrackedLinkByURL(ctx, connection, linkURL)
	if err != nil {
		return ports.LinkRecord{}, err
	}

	if err = createSubscription(ctx, connection, chatID, trackedLink.ID, tags); err != nil {
		return ports.LinkRecord{}, err
	}

	return ports.NewLinkRecord(&trackedLink, domain.Subscription{
		ChatID: chatID,
		LinkID: trackedLink.ID,
		Tags:   tags,
	}), nil
}

func upsertTrackedLink(
	ctx context.Context,
	connection postgres.Connection,
	linkURL string,
	source domain.LinkSource,
) error {
	_, err := connection.Exec(
		ctx,
		`
			INSERT INTO links (url, source, last_observed_updated_at)
			VALUES ($1, $2, NOW())
			ON CONFLICT (url) DO NOTHING
		`,
		linkURL,
		source,
	)
	if err != nil {
		return fmt.Errorf("insert link url=%q: %w", linkURL, err)
	}

	return nil
}

func createSubscription(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
	tags []string,
) error {
	if err := insertSubscription(ctx, connection, chatID, linkID); err != nil {
		return err
	}

	return insertSubscriptionTags(ctx, connection, chatID, linkID, tags)
}

func insertSubscription(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) error {
	_, err := connection.Exec(
		ctx,
		`
			INSERT INTO subscriptions (chat_id, link_id)
			VALUES ($1, $2)
		`,
		chatID,
		linkID,
	)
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

func insertSubscriptionTags(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
	tags []string,
) error {
	for _, tag := range tags {
		_, err := connection.Exec(
			ctx,
			`
				INSERT INTO subscription_tags (chat_id, link_id, tag)
				VALUES ($1, $2, $3)
			`,
			chatID,
			linkID,
			tag,
		)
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

		record, removeErr = removeLinkRecord(ctx, connection, chatID, linkURL)

		return removeErr
	})
	if err != nil {
		return ports.LinkRecord{}, fmt.Errorf("remove link tx: %w", err)
	}

	return record, nil
}

func removeLinkRecord(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkURL string,
) (ports.LinkRecord, error) {
	if err := ensureChatExists(ctx, connection, chatID); err != nil {
		return ports.LinkRecord{}, err
	}

	trackedLink, err := getTrackedLinkByURL(ctx, connection, linkURL)
	if err != nil {
		return ports.LinkRecord{}, err
	}

	tags, err := getSubscriptionTagsForRemoval(ctx, connection, chatID, trackedLink.ID)
	if err != nil {
		return ports.LinkRecord{}, err
	}

	if err = deleteSubscription(ctx, connection, chatID, trackedLink.ID); err != nil {
		return ports.LinkRecord{}, err
	}

	if err = deleteOrphanTrackedLink(ctx, connection, trackedLink.ID); err != nil {
		return ports.LinkRecord{}, err
	}

	return ports.NewLinkRecord(&trackedLink, domain.Subscription{
		ChatID: chatID,
		LinkID: trackedLink.ID,
		Tags:   tags,
	}), nil
}

func getSubscriptionTagsForRemoval(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) ([]string, error) {
	exists, err := subscriptionExists(ctx, connection, chatID, linkID)
	if err != nil {
		return nil, err
	}

	if !exists {
		return nil, appscrapper.ErrLinkNotFound
	}

	return listSubscriptionTags(ctx, connection, chatID, linkID)
}

func deleteSubscription(
	ctx context.Context,
	connection postgres.Connection,
	chatID domain.ChatID,
	linkID domain.LinkID,
) error {
	commandTag, err := connection.Exec(
		ctx,
		`
			DELETE FROM subscriptions
			WHERE chat_id = $1 AND link_id = $2
		`,
		chatID,
		linkID,
	)
	if err != nil {
		return fmt.Errorf("delete subscription chat_id=%d link_id=%d: %w", chatID, linkID, err)
	}

	if commandTag.RowsAffected() == 0 {
		return appscrapper.ErrLinkNotFound
	}

	return nil
}

func deleteOrphanTrackedLink(ctx context.Context, connection postgres.Connection, linkID domain.LinkID) error {
	_, err := connection.Exec(
		ctx,
		`
			DELETE FROM links
			WHERE id = $1
			  AND NOT EXISTS (
				  SELECT 1
				  FROM subscriptions
				  WHERE link_id = $1
			  )
		`,
		linkID,
	)
	if err != nil {
		return fmt.Errorf("delete orphan link link_id=%d: %w", linkID, err)
	}

	return nil
}
