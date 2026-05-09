package di

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"

	"google.golang.org/grpc"

	appruntime "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/runtime"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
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

func NewScrapperContainer(baseLogger *slog.Logger) (*ScrapperContainer, error) {
	if baseLogger == nil {
		return nil, errors.New("base logger is nil")
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	repository, transactor, repositoryCloseFn, err := newRepository(context.Background(), &cfg)
	if err != nil {
		return nil, err
	}

	metadataFetcher, err := newMetadataFetcher(&cfg)
	if err != nil {
		_ = repositoryCloseFn()
		return nil, err
	}

	useCases, err := newScrapperUseCases(repository, metadataFetcher)
	if err != nil {
		_ = repositoryCloseFn()
		return nil, err
	}

	responseCache, responseCacheCloseFn, err := newResponseCache(&cfg.Cache)
	if err != nil {
		_ = repositoryCloseFn()
		return nil, err
	}

	incomingTransport, err := newScrapperIncomingTransport(baseLogger, &cfg, useCases, responseCache)
	if err != nil {
		_ = appruntime.JoinClosers(repositoryCloseFn, responseCacheCloseFn)()
		return nil, err
	}

	botSenderDeps, err := newBotSenderDependencies(baseLogger, &cfg, repository)
	if err != nil {
		_ = appruntime.JoinClosers(repositoryCloseFn, responseCacheCloseFn)()
		return nil, err
	}

	checkLinkUpdatesUseCase, err := newCheckLinkUpdatesUseCase(repository, transactor, metadataFetcher, botSenderDeps.sender)
	if err != nil {
		_ = appruntime.JoinClosers(repositoryCloseFn, responseCacheCloseFn, botSenderDeps.closeFn)()
		return nil, err
	}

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

	return &ScrapperContainer{
		HTTPServer: incomingTransport.httpServer,
		GRPCServer: incomingTransport.grpcServer,
		GRPCAddr:   incomingTransport.grpcAddr,
		Runner:     schedulerRunner,
		closeFn:    appruntime.JoinClosers(repositoryCloseFn, responseCacheCloseFn, botSenderDeps.closeFn, schedulerCloseFn),
	}, nil
}

func (c *ScrapperContainer) Close() error {
	if c == nil || c.closeFn == nil {
		return nil
	}

	return c.closeFn()
}
