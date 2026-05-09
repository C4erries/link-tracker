package di

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	grpcHealth "google.golang.org/grpc/health/grpc_health_v1"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	grpcin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/grpc"
	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http"
	gocronscheduler "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/scheduler/gocron"
	botgrpc "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/grpc"
	bothttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/http"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/memory"
	metadatahttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/metadata/http"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres"
	rawsql "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/sql"
	squirrelrepo "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/postgres/squirrel"
)

const httpReadHeaderTimeout = 5 * time.Second

type SchedulerRunner interface {
	Run(ctx context.Context) error
}

type scrapperRepository interface {
	appports.Repository
	appports.LinkTagsRepository
	query.LinkTagsQuerier
}

type scrapperMetadataFetcher interface {
	appports.LinkMetadataFetcher
	appports.LinkChangeObserver
}

type ScrapperContainer struct {
	HTTPServer *nethttp.Server
	GRPCServer *grpc.Server
	GRPCAddr   string
	Runner     SchedulerRunner
	closeFn    func()
}

func noopClose() {
}

func closeAll(closeFns ...func()) {
	for _, closeFn := range closeFns {
		closeFn()
	}
}

func newRepository(ctx context.Context, cfg *config.Config) (scrapperRepository, func(), error) {
	switch cfg.DB.AccessType {
	case config.AccessTypeMemory:
		repository := memory.NewRepository()
		return repository, repository.Close, nil
	case config.AccessTypeSQL:
		pool, err := postgres.NewPool(ctx, &cfg.DB.Postgres)
		if err != nil {
			return nil, noopClose, fmt.Errorf("create sql repository dependencies: %w", err)
		}

		return rawsql.NewRepository(pool), func() {
			pool.Close()
		}, nil
	case config.AccessTypeSquirrel:
		pool, err := postgres.NewPool(ctx, &cfg.DB.Postgres)
		if err != nil {
			return nil, noopClose, fmt.Errorf("create squirrel repository dependencies: %w", err)
		}

		return squirrelrepo.NewRepository(pool), func() {
			pool.Close()
		}, nil
	default:
		return nil, noopClose, fmt.Errorf("unsupported db access type: %s", cfg.DB.AccessType)
	}
}

func NewScrapperContainer(baseLogger *slog.Logger) (*ScrapperContainer, error) {
	if baseLogger == nil {
		return nil, errors.New("base logger is nil")
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	repository, repositoryCloseFn, err := newRepository(context.Background(), &cfg)
	if err != nil {
		return nil, err
	}

	metadataFetcher, err := newMetadataFetcher(&cfg)
	if err != nil {
		repositoryCloseFn()
		return nil, err
	}

	useCases, err := newScrapperUseCases(repository, metadataFetcher)
	if err != nil {
		repositoryCloseFn()
		return nil, err
	}

	incomingTransport, err := newScrapperIncomingTransport(baseLogger, &cfg, useCases)
	if err != nil {
		repositoryCloseFn()
		return nil, err
	}

	botSenderDeps, err := newBotSenderDependencies(&cfg)
	if err != nil {
		repositoryCloseFn()
		return nil, err
	}

	checkLinkUpdatesUseCase, err := command.NewCheckLinkUpdatesHandler(repository, metadataFetcher, botSenderDeps.sender)
	if err != nil {
		closeAll(repositoryCloseFn, botSenderDeps.closeFn)
		return nil, fmt.Errorf("create check link updates use case: %w", err)
	}

	schedulerRunner, err := gocronscheduler.NewRunner(
		baseLogger.With(slog.String("component", "scheduler_runner")),
		checkLinkUpdatesUseCase,
		time.Duration(cfg.Scheduler.CheckIntervalSec)*time.Second,
		//nolint:gosec // scheduler.batch_size is validated in config before container construction.
		uint64(cfg.Scheduler.BatchSize),
		cfg.Scheduler.Workers,
	)
	if err != nil {
		closeAll(repositoryCloseFn, botSenderDeps.closeFn)
		return nil, fmt.Errorf("create scheduler runner: %w", err)
	}

	return &ScrapperContainer{
		HTTPServer: incomingTransport.httpServer,
		GRPCServer: incomingTransport.grpcServer,
		GRPCAddr:   incomingTransport.grpcAddr,
		Runner:     schedulerRunner,
		closeFn: func() {
			closeAll(repositoryCloseFn, botSenderDeps.closeFn)
		},
	}, nil
}

func (c *ScrapperContainer) Close() {
	if c == nil {
		return
	}

	c.closeFn()
}

type scrapperUseCases struct {
	registerChat   *command.RegisterChatHandler
	unregisterChat *command.UnregisterChatHandler
	addLink        *command.AddLinkHandler
	removeLink     *command.RemoveLinkHandler
	listLinks      *query.ListLinksHandler
	addLinkTag     *command.AddLinkTagHandler
	removeLinkTag  *command.RemoveLinkTagHandler
	listLinkTags   *query.ListLinkTagsHandler
}

type scrapperIncomingTransport struct {
	httpServer *nethttp.Server
	grpcServer *grpc.Server
	grpcAddr   string
}

type botSenderDependencies struct {
	sender  appports.LinkUpdateSender
	closeFn func()
}

func newMetadataFetcher(cfg *config.Config) (scrapperMetadataFetcher, error) {
	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{
		GitHubBaseURL:        cfg.Metadata.GitHub.BaseURL,
		GitHubToken:          cfg.Metadata.GitHub.Token,
		StackOverflowBaseURL: cfg.Metadata.StackOverflow.BaseURL,
	}, time.Duration(cfg.Metadata.TimeoutSec)*time.Second)
	if err != nil {
		return nil, fmt.Errorf("create metadata fetcher: %w", err)
	}

	return fetcher, nil
}

func newScrapperUseCases(repository scrapperRepository, metadataFetcher appports.LinkMetadataFetcher) (scrapperUseCases, error) {
	registerChat, err := command.NewRegisterChatHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create register chat use case: %w", err)
	}

	unregisterChat, err := command.NewUnregisterChatHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create unregister chat use case: %w", err)
	}

	addLink, err := command.NewAddLinkHandler(repository, metadataFetcher)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create add link use case: %w", err)
	}

	removeLink, err := command.NewRemoveLinkHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create remove link use case: %w", err)
	}

	listLinks, err := query.NewListLinksHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create list links query: %w", err)
	}

	addLinkTag, err := command.NewAddLinkTagHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create add link tag use case: %w", err)
	}

	removeLinkTag, err := command.NewRemoveLinkTagHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create remove link tag use case: %w", err)
	}

	listLinkTags, err := query.NewListLinkTagsHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create list link tags query: %w", err)
	}

	return scrapperUseCases{
		registerChat:   registerChat,
		unregisterChat: unregisterChat,
		addLink:        addLink,
		removeLink:     removeLink,
		listLinks:      listLinks,
		addLinkTag:     addLinkTag,
		removeLinkTag:  removeLinkTag,
		listLinkTags:   listLinkTags,
	}, nil
}

func newScrapperIncomingTransport(
	baseLogger *slog.Logger,
	cfg *config.Config,
	useCases scrapperUseCases,
) (scrapperIncomingTransport, error) {
	switch cfg.Bot.Transport {
	case config.TransportHTTP:
		return newScrapperHTTPTransport(baseLogger, cfg, useCases)
	case config.TransportGRPC:
		return newScrapperGRPCTransport(baseLogger, cfg, useCases)
	default:
		return scrapperIncomingTransport{}, fmt.Errorf("unsupported bot transport: %s", cfg.Bot.Transport)
	}
}

func newScrapperHTTPTransport(
	baseLogger *slog.Logger,
	cfg *config.Config,
	useCases scrapperUseCases,
) (scrapperIncomingTransport, error) {
	handler, err := httpin.NewHandler(
		baseLogger.With(slog.String("component", "http_handler")),
		useCases.registerChat,
		useCases.unregisterChat,
		useCases.addLink,
		useCases.removeLink,
		useCases.listLinks,
		useCases.addLinkTag,
		useCases.removeLinkTag,
		useCases.listLinkTags,
	)
	if err != nil {
		return scrapperIncomingTransport{}, fmt.Errorf("create http handler: %w", err)
	}

	mux := nethttp.NewServeMux()
	if err = handler.Register(mux); err != nil {
		return scrapperIncomingTransport{}, fmt.Errorf("register http handler: %w", err)
	}

	if err = httpin.RegisterHealthRoute(mux); err != nil {
		return scrapperIncomingTransport{}, fmt.Errorf("register health route: %w", err)
	}

	return scrapperIncomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           mux,
			ReadHeaderTimeout: httpReadHeaderTimeout,
		},
	}, nil
}

func newScrapperGRPCTransport(
	baseLogger *slog.Logger,
	cfg *config.Config,
	useCases scrapperUseCases,
) (scrapperIncomingTransport, error) {
	grpcHandler, err := grpcin.NewServer(
		baseLogger.With(slog.String("component", "grpc_handler")),
		useCases.registerChat,
		useCases.unregisterChat,
		useCases.addLink,
		useCases.removeLink,
		useCases.listLinks,
	)
	if err != nil {
		return scrapperIncomingTransport{}, fmt.Errorf("create grpc handler: %w", err)
	}

	grpcServer := grpc.NewServer()
	healthServer := health.NewServer()
	healthServer.SetServingStatus("", grpcHealth.HealthCheckResponse_SERVING)
	grpcHealth.RegisterHealthServer(grpcServer, healthServer)

	if err = grpcHandler.Register(grpcServer); err != nil {
		return scrapperIncomingTransport{}, fmt.Errorf("register grpc handler: %w", err)
	}

	healthMux := nethttp.NewServeMux()
	if err = httpin.RegisterHealthRoute(healthMux); err != nil {
		return scrapperIncomingTransport{}, fmt.Errorf("register health route: %w", err)
	}

	return scrapperIncomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           healthMux,
			ReadHeaderTimeout: httpReadHeaderTimeout,
		},
		grpcServer: grpcServer,
		grpcAddr:   cfg.GRPC.Addr,
	}, nil
}

func newBotSenderDependencies(cfg *config.Config) (botSenderDependencies, error) {
	timeout := time.Duration(cfg.Bot.TimeoutSec) * time.Second

	switch cfg.Bot.Transport {
	case config.TransportHTTP:
		httpSender, err := bothttp.NewSender(cfg.Bot.HTTP.BaseURL, timeout)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot http sender: %w", err)
		}

		return botSenderDependencies{sender: httpSender, closeFn: noopClose}, nil
	case config.TransportGRPC:
		grpcSender, err := botgrpc.NewSender(cfg.Bot.GRPC.Target, timeout)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot grpc sender: %w", err)
		}

		return botSenderDependencies{
			sender: grpcSender,
			closeFn: func() {
				_ = grpcSender.Close()
			},
		}, nil
	default:
		return botSenderDependencies{}, fmt.Errorf("unsupported bot transport: %s", cfg.Bot.Transport)
	}
}
