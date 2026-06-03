package di

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"time"

	"google.golang.org/grpc"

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

	repository, transactor, repositoryCloseFn, err := newRepository(context.Background(), &cfg)
	if err != nil {
		return nil, err
	}

	instrumentedRepo := postgresout.NewRepositoryDecorator(repository, m)

	rawMetadataFetcher, err := newMetadataFetcher(&cfg)
	if err != nil {
		_ = repositoryCloseFn()
		return nil, err
	}

	instrumentedFetcher := metadatahttp.NewMetadataFetcherDecorator(rawMetadataFetcher, m)

	useCases, err := newScrapperUseCases(instrumentedRepo, instrumentedFetcher)
	if err != nil {
		_ = repositoryCloseFn()
		return nil, err
	}

	responseCache, responseCacheCloseFn, err := newResponseCache(&cfg.Cache)
	if err != nil {
		_ = repositoryCloseFn()
		return nil, err
	}

	incomingTransport, err := newScrapperIncomingTransport(baseLogger, &cfg, useCases, responseCache, reg, m)
	if err != nil {
		_ = appruntime.JoinClosers(repositoryCloseFn, responseCacheCloseFn)()
		return nil, err
	}

	// Raw (undecorated) repository is required here because newBotSenderDependencies
	// does type assertions for outbox transport (repository.(appports.LinkUpdateSender))
	botSenderDeps, err := newBotSenderDependencies(baseLogger, &cfg, repository)
	if err != nil {
		_ = appruntime.JoinClosers(repositoryCloseFn, responseCacheCloseFn)()
		return nil, err
	}

	scope, scopeType := outgoingSenderLabels(&cfg)
	instrumentedSender := botout.NewSenderDecorator(botSenderDeps.sender, m, scope, scopeType)

	checkLinkUpdatesUseCase, err := newCheckLinkUpdatesUseCase(instrumentedRepo, transactor, instrumentedFetcher, instrumentedSender)
	if err != nil {
		_ = appruntime.JoinClosers(repositoryCloseFn, responseCacheCloseFn, botSenderDeps.closeFn)()
		return nil, err
	}

	// Raw repository is required here too: newSchedulerRunner does
	// repository.(outboxscheduler.Repository) for outbox transport
	schedulerRunner, schedulerCloseFn, err := newSchedulerRunner(
		baseLogger,
		&cfg,
		checkLinkUpdatesUseCase,
		repository,
	)
	if err != nil {
		_ = appruntime.JoinClosers(repositoryCloseFn, responseCacheCloseFn, botSenderDeps.closeFn)()
		return nil, fmt.Errorf("create scheduler runner: %w", err)
	}

	composedRun := schedulerRunner.Run
	if counter, ok := repository.(scrappermetrics.ActiveLinksCounter); ok {
		gaugeInterval := time.Duration(cfg.Scheduler.CheckIntervalSec) * time.Second
		gaugeUpdaterFn := scrappermetrics.NewGaugeUpdaterRunFunc(counter, m, gaugeInterval, baseLogger)
		composedRun = appruntime.ComposeRunFuncs(schedulerRunner.Run, gaugeUpdaterFn)
	}

	return &ScrapperContainer{
		HTTPServer: incomingTransport.httpServer,
		GRPCServer: incomingTransport.grpcServer,
		GRPCAddr:   incomingTransport.grpcAddr,
		Runner:     &runFuncRunner{fn: composedRun},
		closeFn:    appruntime.JoinClosers(repositoryCloseFn, responseCacheCloseFn, botSenderDeps.closeFn, schedulerCloseFn),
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
