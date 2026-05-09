package di

import (
	"context"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	grpcHealth "google.golang.org/grpc/health/grpc_health_v1"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	grpcin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/grpc"
	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability/ratelimit"
)

const httpReadHeaderTimeout = 5 * time.Second

type scrapperIncomingTransport struct {
	httpServer *nethttp.Server
	grpcServer *grpc.Server
	grpcAddr   string
}

func newScrapperIncomingTransport(
	baseLogger *slog.Logger,
	cfg *config.Config,
	useCases scrapperUseCases,
	responseCache httpin.ResponseCache,
) (scrapperIncomingTransport, error) {
	switch cfg.API.Transport {
	case config.TransportHTTP:
		return newScrapperHTTPTransport(baseLogger, cfg, useCases, responseCache)
	case config.TransportGRPC:
		return newScrapperGRPCTransport(baseLogger, cfg, useCases)
	default:
		return scrapperIncomingTransport{}, fmt.Errorf("unsupported api transport: %s", cfg.API.Transport)
	}
}

func newScrapperHTTPTransport(
	baseLogger *slog.Logger,
	cfg *config.Config,
	useCases scrapperUseCases,
	responseCache httpin.ResponseCache,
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
		responseCache,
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

	rootHandler, err := wrapWithRateLimit(mux, &cfg.HTTP.RateLimit)
	if err != nil {
		return scrapperIncomingTransport{}, fmt.Errorf("wrap with rate limit: %w", err)
	}

	return scrapperIncomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           rootHandler,
			ReadHeaderTimeout: httpReadHeaderTimeout,
		},
	}, nil
}

func wrapWithRateLimit(next nethttp.Handler, cfg *config.RateLimitConfig) (nethttp.Handler, error) {
	if cfg == nil || !cfg.Enabled {
		return next, nil
	}

	mw, err := ratelimit.New(context.Background(), ratelimit.Config{
		RPS:               cfg.RPS,
		Burst:             cfg.Burst,
		PerIPTTL:          time.Duration(cfg.PerIPTTLSec) * time.Second,
		TrustForwardedFor: cfg.TrustForwardedFor,
	})
	if err != nil {
		return nil, fmt.Errorf("init rate limit middleware: %w", err)
	}

	return mw.Handler(next), nil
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

	rootHandler, err := wrapWithRateLimit(healthMux, &cfg.HTTP.RateLimit)
	if err != nil {
		return scrapperIncomingTransport{}, fmt.Errorf("wrap with rate limit: %w", err)
	}

	return scrapperIncomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           rootHandler,
			ReadHeaderTimeout: httpReadHeaderTimeout,
		},
		grpcServer: grpcServer,
		grpcAddr:   cfg.GRPC.Addr,
	}, nil
}
