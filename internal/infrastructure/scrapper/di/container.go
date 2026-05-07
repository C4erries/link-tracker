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
	memoryout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/memory"
	metadatahttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/metadata/http"
)

type SchedulerRunner interface {
	Run(ctx context.Context) error
}

type ScrapperContainer struct {
	HTTPServer *nethttp.Server
	GRPCServer *grpc.Server
	GRPCAddr   string
	Runner     SchedulerRunner
	closeFn    func() error
}

func (c *ScrapperContainer) Close() error {
	if c == nil || c.closeFn == nil {
		return nil
	}

	return c.closeFn()
}

func NewScrapperContainer(baseLogger *slog.Logger) (*ScrapperContainer, error) {
	if baseLogger == nil {
		return nil, errors.New("base logger is nil")
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	repository := memoryout.NewRepository()

	metadataFetcher, err := newMetadataFetcher(&cfg)
	if err != nil {
		return nil, err
	}

	useCases, err := newScrapperUseCases(repository, metadataFetcher)
	if err != nil {
		return nil, err
	}

	incomingTransport, err := newScrapperIncomingTransport(baseLogger, &cfg, useCases)
	if err != nil {
		return nil, err
	}

	botSenderDeps, err := newBotSenderDependencies(&cfg)
	if err != nil {
		return nil, err
	}

	checkLinkUpdatesUseCase, err := command.NewCheckLinkUpdatesHandler(repository, metadataFetcher, botSenderDeps.sender)
	if err != nil {
		return nil, fmt.Errorf("create check link updates use case: %w", err)
	}

	schedulerRunner, err := gocronscheduler.NewRunner(
		baseLogger.With(slog.String("component", "scheduler_runner")),
		checkLinkUpdatesUseCase,
		time.Duration(cfg.Scheduler.CheckIntervalSec)*time.Second,
	)
	if err != nil {
		return nil, fmt.Errorf("create scheduler runner: %w", err)
	}

	return &ScrapperContainer{
		HTTPServer: incomingTransport.httpServer,
		GRPCServer: incomingTransport.grpcServer,
		GRPCAddr:   incomingTransport.grpcAddr,
		Runner:     schedulerRunner,
		closeFn:    botSenderDeps.closeFn,
	}, nil
}

type scrapperUseCases struct {
	registerChat   *command.RegisterChatHandler
	unregisterChat *command.UnregisterChatHandler
	addLink        *command.AddLinkHandler
	removeLink     *command.RemoveLinkHandler
	listLinks      *query.ListLinksHandler
}

type scrapperIncomingTransport struct {
	httpServer *nethttp.Server
	grpcServer *grpc.Server
	grpcAddr   string
}

type botSenderDependencies struct {
	sender  appports.LinkUpdateSender
	closeFn func() error
}

func newMetadataFetcher(cfg *config.Config) (appports.LinkMetadataFetcher, error) {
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

func newScrapperUseCases(repository appports.Repository, metadataFetcher appports.LinkMetadataFetcher) (scrapperUseCases, error) {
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

	return scrapperUseCases{
		registerChat:   registerChat,
		unregisterChat: unregisterChat,
		addLink:        addLink,
		removeLink:     removeLink,
		listLinks:      listLinks,
	}, nil
}

func newScrapperIncomingTransport(
	baseLogger *slog.Logger,
	cfg *config.Config,
	useCases scrapperUseCases,
) (scrapperIncomingTransport, error) {
	switch cfg.Bot.Transport {
	case config.TransportHTTP:
		handler, err := httpin.NewHandler(
			baseLogger.With(slog.String("component", "http_handler")),
			useCases.registerChat,
			useCases.unregisterChat,
			useCases.addLink,
			useCases.removeLink,
			useCases.listLinks,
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
				ReadHeaderTimeout: 5 * time.Second,
			},
		}, nil
	case config.TransportGRPC:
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

		return scrapperIncomingTransport{
			grpcServer: grpcServer,
			grpcAddr:   cfg.GRPC.Addr,
		}, nil
	default:
		return scrapperIncomingTransport{}, fmt.Errorf("unsupported bot transport: %s", cfg.Bot.Transport)
	}
}

func newBotSenderDependencies(cfg *config.Config) (botSenderDependencies, error) {
	timeout := time.Duration(cfg.Bot.TimeoutSec) * time.Second

	switch cfg.Bot.Transport {
	case config.TransportHTTP:
		httpSender, err := bothttp.NewSender(cfg.Bot.HTTP.BaseURL, timeout)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot http sender: %w", err)
		}

		return botSenderDependencies{sender: httpSender}, nil
	case config.TransportGRPC:
		grpcSender, err := botgrpc.NewSender(cfg.Bot.GRPC.Target, timeout)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot grpc sender: %w", err)
		}

		return botSenderDependencies{
			sender: grpcSender,
			closeFn: func() error {
				if err := grpcSender.Close(); err != nil {
					return fmt.Errorf("close bot sender: %w", err)
				}

				return nil
			},
		}, nil
	default:
		return botSenderDependencies{}, fmt.Errorf("unsupported bot transport: %s", cfg.Bot.Transport)
	}
}
