//go:build integration
// +build integration

package testcontainers_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	migratepostgres "github.com/golang-migrate/migrate/v4/database/postgres"
	sourceiofs "github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	appquery "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
	rawsql "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/sql"
	squirrelrepo "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/squirrel"
)

const (
	repositoryPostgresImage = "postgres:18-alpine"
	repositoryTestLinkURL   = "https://github.com/golang/go"
	repositoryTestOtherURL  = "https://github.com/golang/tools"
	repositoryTestThirdURL  = "https://github.com/golang/net"
	repositoryTestFourthURL = "https://github.com/golang/mod"
)

type repositoryContract interface {
	appports.Repository
	appports.LinkTagsRepository
	appquery.LinkTagsQuerier
}

type repositoryFactory func(pool *pgxpool.Pool) repositoryContract

type repositoryFixture struct {
	container testcontainers.Container
	pool      *pgxpool.Pool
	dsn       string
	repo      repositoryContract
}

func TestRawSQLRepositoryContract(t *testing.T) {
	runRepositoryContract(t, func(pool *pgxpool.Pool) repositoryContract {
		return rawsql.NewRepository(pool)
	})
}

func TestSquirrelRepositoryContract(t *testing.T) {
	runRepositoryContract(t, func(pool *pgxpool.Pool) repositoryContract {
		return squirrelrepo.NewRepository(pool)
	})
}

func runRepositoryContract(t *testing.T, factory repositoryFactory) {
	t.Helper()

	ctx := context.Background()
	fixture := newRepositoryFixture(t, ctx, factory)
	t.Cleanup(func() {
		fixture.close(t, ctx)
	})

	t.Run("register chat duplicate", func(t *testing.T) {
		fixture.reset(t, ctx)

		err := fixture.repo.RegisterChat(ctx, 101)
		require.NoError(t, err)

		err = fixture.repo.RegisterChat(ctx, 101)
		require.ErrorIs(t, err, appscrapper.ErrChatAlreadyExists)
	})

	t.Run("add list and update link", func(t *testing.T) {
		fixture.reset(t, ctx)

		err := fixture.repo.RegisterChat(ctx, 102)
		require.NoError(t, err)

		record, err := fixture.repo.AddLink(ctx, 102, repositoryTestLinkURL, []string{"work", "backend"})
		require.NoError(t, err)
		require.Equal(t, repositoryTestLinkURL, record.URL)
		require.Equal(t, domain.LinkSourceGithubRepo, record.Source)
		require.ElementsMatch(t, []string{"work", "backend"}, record.Tags)

		links, err := fixture.repo.ListLinks(ctx, 102, 0, 0)
		require.NoError(t, err)
		require.Len(t, links, 1)
		require.Equal(t, repositoryTestLinkURL, links[0].URL)
		require.Equal(t, domain.LinkSourceGithubRepo, links[0].Source)
		require.ElementsMatch(t, []string{"work", "backend"}, links[0].Tags)

		checkedAt := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
		observedAt := time.Date(2026, time.January, 2, 4, 5, 6, 0, time.UTC)
		err = fixture.repo.UpdateTrackedLinkCheckState(ctx, domain.LinkID(record.ID), checkedAt, observedAt)
		require.NoError(t, err)

		trackedLinks, err := fixture.repo.ListTrackedLinks(ctx, 0, 0)
		require.NoError(t, err)
		require.Len(t, trackedLinks, 1)
		require.Equal(t, checkedAt, trackedLinks[0].LastCheckedAt)
		require.Equal(t, observedAt, trackedLinks[0].LastObservedUpdatedAt)
	})

	t.Run("duplicate link for same chat", func(t *testing.T) {
		fixture.reset(t, ctx)

		err := fixture.repo.RegisterChat(ctx, 103)
		require.NoError(t, err)

		_, err = fixture.repo.AddLink(ctx, 103, repositoryTestLinkURL, nil)
		require.NoError(t, err)

		_, err = fixture.repo.AddLink(ctx, 103, repositoryTestLinkURL, nil)
		require.ErrorIs(t, err, appscrapper.ErrLinkAlreadyExists)
	})

	t.Run("shared link keeps tracked resource until last subscription removed", func(t *testing.T) {
		fixture.reset(t, ctx)

		err := fixture.repo.RegisterChat(ctx, 201)
		require.NoError(t, err)
		err = fixture.repo.RegisterChat(ctx, 202)
		require.NoError(t, err)

		first, err := fixture.repo.AddLink(ctx, 201, repositoryTestLinkURL, []string{"backend"})
		require.NoError(t, err)
		_, err = fixture.repo.AddLink(ctx, 202, repositoryTestLinkURL, []string{"lang"})
		require.NoError(t, err)

		trackedLinks, err := fixture.repo.ListTrackedLinks(ctx, 0, 0)
		require.NoError(t, err)
		require.Len(t, trackedLinks, 1)

		subscriptions, err := fixture.repo.ListSubscriptionsByLinkID(ctx, domain.LinkID(first.ID))
		require.NoError(t, err)
		require.Len(t, subscriptions, 2)
		require.Equal(t, []domain.ChatID{201, 202}, subscriptionChatIDs(subscriptions))

		removed, err := fixture.repo.RemoveLink(ctx, 201, repositoryTestLinkURL)
		require.NoError(t, err)
		require.Equal(t, repositoryTestLinkURL, removed.URL)
		require.ElementsMatch(t, []string{"backend"}, removed.Tags)

		trackedLinks, err = fixture.repo.ListTrackedLinks(ctx, 0, 0)
		require.NoError(t, err)
		require.Len(t, trackedLinks, 1)

		subscriptions, err = fixture.repo.ListSubscriptionsByLinkID(ctx, domain.LinkID(first.ID))
		require.NoError(t, err)
		require.Len(t, subscriptions, 1)
		require.Equal(t, []domain.ChatID{202}, subscriptionChatIDs(subscriptions))

		_, err = fixture.repo.RemoveLink(ctx, 202, repositoryTestLinkURL)
		require.NoError(t, err)

		trackedLinks, err = fixture.repo.ListTrackedLinks(ctx, 0, 0)
		require.NoError(t, err)
		require.Len(t, trackedLinks, 0)

		_, err = fixture.repo.ListSubscriptionsByLinkID(ctx, domain.LinkID(first.ID))
		require.ErrorIs(t, err, appscrapper.ErrLinkNotFound)
	})

	t.Run("remove chat cleans orphan links", func(t *testing.T) {
		fixture.reset(t, ctx)

		err := fixture.repo.RegisterChat(ctx, 301)
		require.NoError(t, err)

		_, err = fixture.repo.AddLink(ctx, 301, repositoryTestOtherURL, []string{"go"})
		require.NoError(t, err)

		err = fixture.repo.RemoveChat(ctx, 301)
		require.NoError(t, err)

		trackedLinks, err := fixture.repo.ListTrackedLinks(ctx, 0, 0)
		require.NoError(t, err)
		require.Len(t, trackedLinks, 0)

		_, err = fixture.repo.ListLinks(ctx, 301, 0, 0)
		require.ErrorIs(t, err, appscrapper.ErrChatNotFound)
	})

	t.Run("typed errors for invalid operations", func(t *testing.T) {
		fixture.reset(t, ctx)

		_, err := fixture.repo.AddLink(ctx, 401, repositoryTestLinkURL, nil)
		require.ErrorIs(t, err, appscrapper.ErrChatNotFound)

		_, err = fixture.repo.RemoveLink(ctx, 401, repositoryTestLinkURL)
		require.ErrorIs(t, err, appscrapper.ErrChatNotFound)

		err = fixture.repo.RegisterChat(ctx, 402)
		require.NoError(t, err)

		_, err = fixture.repo.AddLink(ctx, 402, "https://example.com/unsupported", nil)
		require.ErrorIs(t, err, appscrapper.ErrLinkUnsupportedSource)

		_, err = fixture.repo.ListLinks(ctx, 999, 0, 0)
		require.ErrorIs(t, err, appscrapper.ErrChatNotFound)

		_, err = fixture.repo.ListSubscriptionsByLinkID(ctx, 999)
		require.ErrorIs(t, err, appscrapper.ErrLinkNotFound)

		err = fixture.repo.UpdateTrackedLinkCheckState(ctx, 999, time.Now().UTC(), time.Now().UTC())
		require.ErrorIs(t, err, appscrapper.ErrLinkNotFound)
	})

	t.Run("manage link tags separately", func(t *testing.T) {
		fixture.reset(t, ctx)

		err := fixture.repo.RegisterChat(ctx, 501)
		require.NoError(t, err)

		_, err = fixture.repo.AddLink(ctx, 501, repositoryTestLinkURL, nil)
		require.NoError(t, err)

		err = fixture.repo.AddLinkTag(ctx, 501, repositoryTestLinkURL, "backend")
		require.NoError(t, err)

		err = fixture.repo.AddLinkTag(ctx, 501, repositoryTestLinkURL, "golang")
		require.NoError(t, err)

		err = fixture.repo.AddLinkTag(ctx, 501, repositoryTestLinkURL, "backend")
		require.ErrorIs(t, err, appscrapper.ErrTagAlreadyExists)

		tags, err := fixture.repo.ListLinkTags(ctx, 501, repositoryTestLinkURL, 0, 0)
		require.NoError(t, err)
		require.Equal(t, []string{"backend", "golang"}, tags)

		err = fixture.repo.RemoveLinkTag(ctx, 501, repositoryTestLinkURL, "backend")
		require.NoError(t, err)

		tags, err = fixture.repo.ListLinkTags(ctx, 501, repositoryTestLinkURL, 0, 0)
		require.NoError(t, err)
		require.Equal(t, []string{"golang"}, tags)

		err = fixture.repo.RemoveLinkTag(ctx, 501, repositoryTestLinkURL, "backend")
		require.ErrorIs(t, err, appscrapper.ErrTagNotFound)
	})

	t.Run("find tracked links for check respects due filter order and limit", func(t *testing.T) {
		fixture.reset(t, ctx)

		err := fixture.repo.RegisterChat(ctx, 601)
		require.NoError(t, err)

		first, err := fixture.repo.AddLink(ctx, 601, repositoryTestLinkURL, nil)
		require.NoError(t, err)

		second, err := fixture.repo.AddLink(ctx, 601, repositoryTestOtherURL, nil)
		require.NoError(t, err)

		third, err := fixture.repo.AddLink(ctx, 601, repositoryTestThirdURL, nil)
		require.NoError(t, err)

		fourth, err := fixture.repo.AddLink(ctx, 601, repositoryTestFourthURL, nil)
		require.NoError(t, err)

		checkedBefore := time.Date(2026, time.January, 10, 12, 0, 0, 0, time.UTC)

		err = fixture.repo.UpdateTrackedLinkCheckState(
			ctx,
			domain.LinkID(second.ID),
			checkedBefore.Add(-2*time.Hour),
			time.Time{},
		)
		require.NoError(t, err)

		err = fixture.repo.UpdateTrackedLinkCheckState(
			ctx,
			domain.LinkID(third.ID),
			checkedBefore.Add(-1*time.Hour),
			time.Time{},
		)
		require.NoError(t, err)

		err = fixture.repo.UpdateTrackedLinkCheckState(
			ctx,
			domain.LinkID(fourth.ID),
			checkedBefore,
			time.Time{},
		)
		require.NoError(t, err)

		trackedLinks, err := fixture.repo.FindTrackedLinksForCheck(ctx, checkedBefore, 3)
		require.NoError(t, err)
		require.Len(t, trackedLinks, 3)
		require.Equal(t, []domain.LinkID{
			domain.LinkID(first.ID),
			domain.LinkID(second.ID),
			domain.LinkID(third.ID),
		}, trackedLinkIDs(trackedLinks))

		err = fixture.repo.UpdateTrackedLinkCheckState(
			ctx,
			domain.LinkID(first.ID),
			checkedBefore,
			time.Time{},
		)
		require.NoError(t, err)

		trackedLinks, err = fixture.repo.FindTrackedLinksForCheck(ctx, checkedBefore, 10)
		require.NoError(t, err)
		require.Equal(t, []domain.LinkID{
			domain.LinkID(second.ID),
			domain.LinkID(third.ID),
		}, trackedLinkIDs(trackedLinks))
	})
}

func newRepositoryFixture(t *testing.T, ctx context.Context, factory repositoryFactory) *repositoryFixture {
	t.Helper()

	container := startPostgresContainer(t, ctx)
	postgresCfg := newRepositoryPostgresConfig(t, ctx, container)
	dsn := repositoryDSN(postgresCfg)
	pool := newRepositoryPool(t, ctx, postgresCfg)
	applyMigrations(t, ctx, dsn)

	return &repositoryFixture{
		container: container,
		pool:      pool,
		dsn:       dsn,
		repo:      factory(pool),
	}
}

func (f *repositoryFixture) reset(t *testing.T, ctx context.Context) {
	t.Helper()

	_, err := f.pool.Exec(ctx, `DROP SCHEMA IF EXISTS public CASCADE`)
	require.NoError(t, err)

	_, err = f.pool.Exec(ctx, `CREATE SCHEMA public`)
	require.NoError(t, err)

	_, err = f.pool.Exec(ctx, `GRANT ALL ON SCHEMA public TO public`)
	require.NoError(t, err)

	applyMigrations(t, ctx, f.dsn)
}

func (f *repositoryFixture) close(t *testing.T, ctx context.Context) {
	t.Helper()

	if f.pool != nil {
		f.pool.Close()
	}

	if f.container != nil {
		require.NoError(t, f.container.Terminate(ctx))
	}
}

func startPostgresContainer(t *testing.T, ctx context.Context) testcontainers.Container {
	t.Helper()

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        repositoryPostgresImage,
			ExposedPorts: []string{"5432/tcp"},
			Env: map[string]string{
				"POSTGRES_DB":       "scrapper",
				"POSTGRES_USER":     "postgres",
				"POSTGRES_PASSWORD": "postgres",
			},
			WaitingFor: wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60 * time.Second),
		},
		Started: true,
	})
	require.NoError(t, err)

	return container
}

func newRepositoryPostgresConfig(t *testing.T, ctx context.Context, container testcontainers.Container) *config.PostgresConfig {
	t.Helper()

	host, err := container.Host(ctx)
	require.NoError(t, err)

	port, err := container.MappedPort(ctx, "5432/tcp")
	require.NoError(t, err)

	portNumber, err := strconv.Atoi(port.Port())
	require.NoError(t, err)

	return &config.PostgresConfig{
		Host:     host,
		Port:     portNumber,
		Database: "scrapper",
		User:     "postgres",
		Password: "postgres",
		SSLMode:  "disable",
	}
}

func newRepositoryPool(t *testing.T, ctx context.Context, postgresCfg *config.PostgresConfig) *pgxpool.Pool {
	t.Helper()

	pool, err := postgres.NewPool(ctx, postgresCfg)
	require.NoError(t, err)

	return pool
}

func repositoryDSN(postgresCfg *config.PostgresConfig) string {
	return fmt.Sprintf(
		"postgresql://%s:%s@%s:%d/%s?sslmode=%s",
		postgresCfg.User,
		postgresCfg.Password,
		postgresCfg.Host,
		postgresCfg.Port,
		postgresCfg.Database,
		postgresCfg.SSLMode,
	)
}

func applyMigrations(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()

	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, db.Close())
	}()

	require.NoError(t, db.PingContext(ctx))

	driver, err := migratepostgres.WithInstance(db, &migratepostgres.Config{})
	require.NoError(t, err)

	sourceDriver, err := sourceiofs.New(os.DirFS(migrationsDir(t)), ".")
	require.NoError(t, err)

	migrator, err := migrate.NewWithInstance("iofs", sourceDriver, "postgres", driver)
	require.NoError(t, err)
	defer func() {
		sourceErr, databaseErr := migrator.Close()
		require.NoError(t, sourceErr)
		require.NoError(t, databaseErr)
	}()

	err = migrator.Up()
	if err != nil {
		require.ErrorIs(t, err, migrate.ErrNoChange)
	}
}

func migrationsDir(t *testing.T) string {
	t.Helper()

	rootDir, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)

	return filepath.Join(rootDir, "migrations")
}

func subscriptionChatIDs(subscriptions []domain.Subscription) []domain.ChatID {
	chatIDs := make([]domain.ChatID, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		chatIDs = append(chatIDs, subscription.ChatID)
	}

	return chatIDs
}

func trackedLinkIDs(trackedLinks []domain.TrackedLink) []domain.LinkID {
	linkIDs := make([]domain.LinkID, 0, len(trackedLinks))
	for _, trackedLink := range trackedLinks {
		linkIDs = append(linkIDs, trackedLink.ID)
	}

	return linkIDs
}
