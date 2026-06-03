package di

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"

	"google.golang.org/grpc"

	"time"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	appruntime "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/runtime"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	scrappermetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/metrics"
	botout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot"
	metadatahttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/metadata/http"
	postgresout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
	pkgmetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/metrics"
)

type SchedulerRunner interface {
	Run(ctx context.Context) error
}

type runFuncRunner struct {
	fn func(ctx context.Context) error
}

func (r *runFuncRunner) Run(ctx context.Context) error {
	return r.fn(ctx)
}

type ScrapperContainer struct {
	HTTPServer *nethttp.Server
	GRPCServer *grpc.Server
	GRPCAddr   string
	Runner     SchedulerRunner
	closeFn    func() error
}

type scrapperDataLayer struct {
	repo       *postgresout.RepositoryDecorator
	fetcher    *metadatahttp.MetadataFetcherDecorator
	rawRepo    scrapperRepository
	transactor app.Transactor
	closeFn    func() error
}

func newInstrumentedDataLayer(cfg *config.Config, m *scrappermetrics.Metrics) (scrapperDataLayer, error) {
	repository, transactor, closeFn, err := newRepository(context.Background(), cfg)
	if err != nil {
		return scrapperDataLayer{}, err
	}

	rawFetcher, err := newMetadataFetcher(cfg)
	if err != nil {
		_ = closeFn()
		return scrapperDataLayer{}, err
	}

	return scrapperDataLayer{
		repo:       postgresout.NewRepositoryDecorator(repository, m),
		fetcher:    metadatahttp.NewMetadataFetcherDecorator(rawFetcher, m),
		rawRepo:    repository,
		transactor: transactor,
		closeFn:    closeFn,
	}, nil
}

func buildComposedRun(runner SchedulerRunner, rawRepo scrapperRepository, cfg *config.Config, m *scrappermetrics.Metrics, logger *slog.Logger) func(context.Context) error {
	if counter, ok := rawRepo.(scrappermetrics.ActiveLinksCounter); ok {
		interval := time.Duration(cfg.Scheduler.CheckIntervalSec) * time.Second
		return appruntime.ComposeRunFuncs(runner.Run, scrappermetrics.NewGaugeUpdaterRunFunc(counter, m, interval, logger))
	}
	return runner.Run
}

func NewScrapperContainer(baseLogger *slog.Logger) (*ScrapperContainer, error) {
	if baseLogger == nil {
		return nil, errors.New("base logger is nil")
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	reg := pkgmetrics.NewRegistry()
	m := scrappermetrics.New(reg)

	dataLayer, err := newInstrumentedDataLayer(&cfg, m)
	if err != nil {
		return nil, err
	}

	useCases, err := newScrapperUseCases(dataLayer.repo, dataLayer.fetcher)
	if err != nil {
		_ = dataLayer.closeFn()
		return nil, err
	}

	responseCache, responseCacheCloseFn, err := newResponseCache(&cfg.Cache)
	if err != nil {
		_ = dataLayer.closeFn()
		return nil, err
	}

	incomingTransport, err := newScrapperIncomingTransport(baseLogger, &cfg, useCases, responseCache, reg, m)
	if err != nil {
		_ = appruntime.JoinClosers(dataLayer.closeFn, responseCacheCloseFn)()
		return nil, err
	}

	// Raw (undecorated) repository is required here because newBotSenderDependencies
	// does type assertions for outbox transport (repository.(appports.LinkUpdateSender))
	botSenderDeps, err := newBotSenderDependencies(baseLogger, &cfg, dataLayer.rawRepo)
	if err != nil {
		_ = appruntime.JoinClosers(dataLayer.closeFn, responseCacheCloseFn)()
		return nil, err
	}

	scope, scopeType := outgoingSenderLabels(&cfg)
	instrumentedSender := botout.NewSenderDecorator(botSenderDeps.sender, m, scope, scopeType)

	checkLinkUpdatesUseCase, err := newCheckLinkUpdatesUseCase(dataLayer.repo, dataLayer.transactor, dataLayer.fetcher, instrumentedSender)
	if err != nil {
		_ = appruntime.JoinClosers(dataLayer.closeFn, responseCacheCloseFn, botSenderDeps.closeFn)()
		return nil, fmt.Errorf("create check link updates use case: %w", err)
	}

	// Raw repository is required here too: newSchedulerRunner does
	// repository.(outboxscheduler.Repository) for outbox transport
	schedulerRunner, schedulerCloseFn, err := newSchedulerRunner(
		baseLogger,
		&cfg,
		checkLinkUpdatesUseCase,
		dataLayer.rawRepo,
	)
	if err != nil {
		_ = appruntime.JoinClosers(dataLayer.closeFn, responseCacheCloseFn, botSenderDeps.closeFn)()
		return nil, fmt.Errorf("create scheduler runner: %w", err)
	}

	composedRun := buildComposedRun(schedulerRunner, dataLayer.rawRepo, &cfg, m, baseLogger)

	return &ScrapperContainer{
		HTTPServer: incomingTransport.httpServer,
		GRPCServer: incomingTransport.grpcServer,
		GRPCAddr:   incomingTransport.grpcAddr,
		Runner:     &runFuncRunner{fn: composedRun},
		closeFn:    appruntime.JoinClosers(dataLayer.closeFn, responseCacheCloseFn, botSenderDeps.closeFn, schedulerCloseFn),
	}, nil
}

func (c *ScrapperContainer) Close() error {
	if c == nil || c.closeFn == nil {
		return nil
	}

	return c.closeFn()
}

func outgoingSenderLabels(cfg *config.Config) (scope, scopeType string) {
	if cfg.AIAgent.Enabled {
		return "kafka", cfg.AIAgent.Topic
	}

	switch cfg.Bot.Notifications.Transport {
	case config.TransportKafka:
		return "kafka", config.DefaultBotKafkaTopic
	case config.TransportOutbox:
		return "database", "outbox"
	case config.TransportGRPC:
		return "api", "bot_grpc"
	default:
		return "api", "bot_http"
	}
}
