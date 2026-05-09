package di

import (
	"context"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"time"

	"google.golang.org/grpc"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	grpcin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/grpc"
	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/http"
	kafkain "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/kafka"
	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
	appruntime "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/runtime"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability/ratelimit"
)

const httpReadHeaderTimeout = 5 * time.Second

type incomingTransport struct {
	httpServer *nethttp.Server
	grpcServer *grpc.Server
	grpcAddr   string
	run        appruntime.RunFunc
	closeFn    func() error
}

func newIncomingTransport(
	cfg *config.Config,
	baseLogger *slog.Logger,
	notifyLinkUpdateUseCase *command.NotifyLinkUpdateHandler,
) (incomingTransport, error) {
	switch cfg.Notifications.Transport {
	case config.TransportHTTP:
		return newIncomingHTTPTransport(cfg, baseLogger, notifyLinkUpdateUseCase)
	case config.TransportGRPC:
		return newIncomingGRPCTransport(cfg, notifyLinkUpdateUseCase)
	case config.TransportKafka:
		return newIncomingKafkaTransport(cfg, baseLogger, notifyLinkUpdateUseCase)
	default:
		return incomingTransport{}, fmt.Errorf(
			"unsupported notifications transport: %s",
			cfg.Notifications.Transport,
		)
	}
}

func newIncomingHTTPTransport(
	cfg *config.Config,
	baseLogger *slog.Logger,
	notifyLinkUpdateUseCase *command.NotifyLinkUpdateHandler,
) (incomingTransport, error) {
	updatesHandler, err := httpin.NewUpdatesHandler(
		baseLogger.With(slog.String("component", "updates_http_handler")),
		notifyLinkUpdateUseCase,
	)
	if err != nil {
		return incomingTransport{}, fmt.Errorf("create updates http handler: %w", err)
	}

	mux := nethttp.NewServeMux()
	if err = updatesHandler.Register(mux); err != nil {
		return incomingTransport{}, fmt.Errorf("register updates http handler: %w", err)
	}

	if err = httpin.RegisterHealthRoute(mux); err != nil {
		return incomingTransport{}, fmt.Errorf("register health route: %w", err)
	}

	rootHandler, err := wrapWithRateLimit(mux, &cfg.HTTP.RateLimit)
	if err != nil {
		return incomingTransport{}, fmt.Errorf("wrap with rate limit: %w", err)
	}

	return incomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           rootHandler,
			ReadHeaderTimeout: httpReadHeaderTimeout,
		},
	}, nil
}

func newIncomingGRPCTransport(
	cfg *config.Config,
	notifyLinkUpdateUseCase *command.NotifyLinkUpdateHandler,
) (incomingTransport, error) {
	updatesHandler, err := grpcin.NewServer(notifyLinkUpdateUseCase)
	if err != nil {
		return incomingTransport{}, fmt.Errorf("create updates grpc handler: %w", err)
	}

	grpcServer := grpc.NewServer()
	if err = updatesHandler.Register(grpcServer); err != nil {
		return incomingTransport{}, fmt.Errorf("register updates grpc handler: %w", err)
	}

	healthMux := nethttp.NewServeMux()
	if err = httpin.RegisterHealthRoute(healthMux); err != nil {
		return incomingTransport{}, fmt.Errorf("register health route: %w", err)
	}

	rootHandler, err := wrapWithRateLimit(healthMux, &cfg.HTTP.RateLimit)
	if err != nil {
		return incomingTransport{}, fmt.Errorf("wrap with rate limit: %w", err)
	}

	return incomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           rootHandler,
			ReadHeaderTimeout: httpReadHeaderTimeout,
		},
		grpcServer: grpcServer,
		grpcAddr:   cfg.GRPC.Addr,
	}, nil
}

func newIncomingKafkaTransport(
	cfg *config.Config,
	baseLogger *slog.Logger,
	notifyLinkUpdateUseCase *command.NotifyLinkUpdateHandler,
) (incomingTransport, error) {
	if err := checkSchemaRegistryDependency(
		cfg.Notifications.Kafka.SchemaRegistryURL,
		cfg.Notifications.Kafka.DialTimeoutSec,
		cfg.Reliability,
	); err != nil {
		return incomingTransport{}, fmt.Errorf("check schema registry dependency: %w", err)
	}

	kafkaConsumer, err := kafkain.NewConsumer(
		&cfg.Notifications.Kafka,
		baseLogger.With(slog.String("component", "updates_kafka_handler")),
		notifyLinkUpdateUseCase,
	)
	if err != nil {
		return incomingTransport{}, fmt.Errorf("create updates kafka handler: %w", err)
	}

	healthMux := nethttp.NewServeMux()
	if err = httpin.RegisterHealthRoute(healthMux); err != nil {
		return incomingTransport{}, fmt.Errorf("register health route: %w", err)
	}

	rootHandler, err := wrapWithRateLimit(healthMux, &cfg.HTTP.RateLimit)
	if err != nil {
		return incomingTransport{}, fmt.Errorf("wrap with rate limit: %w", err)
	}

	return incomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           rootHandler,
			ReadHeaderTimeout: httpReadHeaderTimeout,
		},
		run:     kafkaConsumer.Run,
		closeFn: kafkaConsumer.Close,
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

func checkSchemaRegistryDependency(rawURL string, timeoutSec int, relCfg reliability.Config) error {
	timeout := time.Duration(timeoutSec) * time.Second

	httpClient, err := reliability.NewHTTPClient(relCfg, nil)
	if err != nil {
		return fmt.Errorf("create schema registry reliability http client: %w", err)
	}

	checker, err := contractsavro.NewSchemaRegistryClientWithHTTPClient(rawURL, httpClient)
	if err != nil {
		return fmt.Errorf("create schema registry client: %w", err)
	}

	checkCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err = checker.CheckAvailable(checkCtx); err != nil {
		return fmt.Errorf("schema registry availability check: %w", err)
	}

	return nil
}
