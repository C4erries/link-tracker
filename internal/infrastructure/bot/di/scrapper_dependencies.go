package di

import (
	"fmt"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	scrappergrpc "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/scrapper/grpc"
	scrapperhttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/scrapper/http"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

type scrapperDependencies struct {
	gateway                  ports.ScrapperGateway
	trackedLinksQueryGateway query.TrackedLinksQueryGateway
	readinessChecker         ScrapperReadinessChecker
	closeFn                  func() error
}

func newScrapperDependencies(cfg *config.Config) (scrapperDependencies, error) {
	switch cfg.Scrapper.Transport {
	case config.TransportHTTP:
		httpClient, err := reliability.NewHTTPClient(cfg.Reliability, nil)
		if err != nil {
			return scrapperDependencies{}, fmt.Errorf("create scrapper reliability http client: %w", err)
		}

		httpGateway, err := scrapperhttp.NewGatewayWithHTTPClient(cfg.Scrapper.HTTP.BaseURL, httpClient)
		if err != nil {
			return scrapperDependencies{}, fmt.Errorf("create scrapper http client: %w", err)
		}

		healthChecker, err := scrapperhttp.NewHealthCheckerWithHTTPClient(cfg.Scrapper.HTTP.BaseURL, httpClient)
		if err != nil {
			return scrapperDependencies{}, fmt.Errorf("create scrapper http health checker: %w", err)
		}

		return scrapperDependencies{
			gateway:                  httpGateway,
			trackedLinksQueryGateway: httpGateway,
			readinessChecker:         healthChecker,
		}, nil
	case config.TransportGRPC:
		grpcGateway, err := scrappergrpc.NewGateway(
			cfg.Scrapper.GRPC.Target,
			time.Duration(cfg.Scrapper.TimeoutSec)*time.Second,
		)
		if err != nil {
			return scrapperDependencies{}, fmt.Errorf("create scrapper grpc client: %w", err)
		}

		return scrapperDependencies{
			gateway:                  grpcGateway,
			trackedLinksQueryGateway: grpcGateway,
			readinessChecker:         grpcGateway,
			closeFn: func() error {
				if closeErr := grpcGateway.Close(); closeErr != nil {
					return fmt.Errorf("close scrapper client: %w", closeErr)
				}

				return nil
			},
		}, nil
	default:
		return scrapperDependencies{}, fmt.Errorf("unsupported scrapper transport: %s", cfg.Scrapper.Transport)
	}
}
