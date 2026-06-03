package di

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"time"

	"google.golang.org/grpc"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	botmetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/metrics"
	memoryout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/memory"
	scrapperout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/scrapper"
	appruntime "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/runtime"
	pkgmetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/metrics"
)

type BotContainer struct {
	run                    appruntime.RunFunc
	HTTPServer             *nethttp.Server
	MetricsServer          *nethttp.Server
	GRPCServer             *grpc.Server
	GRPCAddr               string
	scrapperReadinessCheck ScrapperReadinessChecker
	closeFn                func() error
}

type ScrapperReadinessChecker interface {
	Check(ctx context.Context) error
}

func NewBotContainer(baseLogger *slog.Logger) (*BotContainer, error) {
	if baseLogger == nil {
		return nil, errors.New("base logger is nil")
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	reg := pkgmetrics.NewRegistry()
	m := botmetrics.New(reg)

	trackRepository, transactor := newBotTrackRepository(&cfg)

	scrapperDeps, err := newScrapperDependencies(&cfg)
	if err != nil {
		return nil, err
	}

	instrumentedGateway := scrapperout.NewGatewayDecorator(scrapperDeps.gateway, scrapperDeps.trackedLinksQueryGateway, m)

	useCases, err := newBotUseCases(trackRepository, transactor, instrumentedGateway, instrumentedGateway)
	if err != nil {
		return nil, err
	}

	registry, err := newCommandRegistry(useCases)
	if err != nil {
		return nil, err
	}

	dispatcher, err := telegram.NewDispatcher(
		baseLogger.With(slog.String("component", "dispatcher")),
		registry,
		telegram.WithDispatcherMetrics(m),
	)
	if err != nil {
		return nil, fmt.Errorf("create dispatcher: %w", err)
	}

	client, err := newTelegramClient(&cfg, baseLogger.With(slog.String("component", "telegram_client")))
	if err != nil {
		return nil, err
	}

	notifyLinkUpdateUseCase, err := newNotifyLinkUpdateUseCase(client, m)
	if err != nil {
		return nil, err
	}

	incomingTransport, err := newIncomingTransport(&cfg, baseLogger, notifyLinkUpdateUseCase)
	if err != nil {
		return nil, err
	}

	if err = setTelegramCommands(client, registry); err != nil {
		return nil, err
	}

	runner, err := telegram.NewRunner(baseLogger.With(slog.String("component", "telegram_runner")), client, dispatcher)
	if err != nil {
		return nil, fmt.Errorf("create runner: %w", err)
	}

	run := appruntime.ComposeRunFuncs(runner.Run, incomingTransport.run)
	closeFn := appruntime.JoinClosers(scrapperDeps.closeFn, incomingTransport.closeFn)

	metricsServer := pkgmetrics.NewServer(cfg.Metrics.Addr, reg)

	return &BotContainer{
		run:                    run,
		HTTPServer:             incomingTransport.httpServer,
		MetricsServer:          metricsServer,
		GRPCServer:             incomingTransport.grpcServer,
		GRPCAddr:               incomingTransport.grpcAddr,
		scrapperReadinessCheck: scrapperDeps.readinessChecker,
		closeFn:                closeFn,
	}, nil
}

func (c *BotContainer) Run(ctx context.Context) error {
	if c == nil {
		return errors.New("bot container is nil")
	}

	if c.run == nil {
		return errors.New("run function is nil")
	}

	return c.run(ctx)
}

func (c *BotContainer) Close() error {
	if c == nil || c.closeFn == nil {
		return nil
	}

	return c.closeFn()
}

func newBotTrackRepository(cfg *config.Config) (*memoryout.TrackRepository, *memoryout.NoopTransactor) {
	storage := memoryout.NewInMemoryStorage(cfg.Storage.Session.TTL, cfg.Storage.Session.MaxSize)
	return memoryout.NewTrackRepository(storage), memoryout.NewNoopTransactor()
}

func (c *BotContainer) WaitScrapperReady(ctx context.Context, logger *slog.Logger) error {
	if c == nil {
		return errors.New("bot container is nil")
	}

	if c.scrapperReadinessCheck == nil {
		return errors.New("scrapper readiness checker is nil")
	}

	if logger == nil {
		return errors.New("logger is nil")
	}

	const (
		checkInterval = time.Second
		checkTimeout  = 2 * time.Second
	)

	for {
		checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
		err := c.scrapperReadinessCheck.Check(checkCtx)

		cancel()

		if err == nil {
			logger.Info("scrapper dependency is ready")
			return nil
		}

		logger.Warn(
			"scrapper dependency is unavailable, retrying",
			slog.String("error", err.Error()),
		)

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait scrapper ready: %w", ctx.Err())
		case <-time.After(checkInterval):
		}
	}
}
