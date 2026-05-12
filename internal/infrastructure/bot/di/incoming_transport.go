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

	return incomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           mux,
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

	return incomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           healthMux,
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

	return incomingTransport{
		httpServer: &nethttp.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           healthMux,
			ReadHeaderTimeout: httpReadHeaderTimeout,
		},
		run:     kafkaConsumer.Run,
		closeFn: kafkaConsumer.Close,
	}, nil
}

func checkSchemaRegistryDependency(rawURL string, timeoutSec int) error {
	timeout := time.Duration(timeoutSec) * time.Second

	checker, err := contractsavro.NewSchemaRegistryClient(rawURL, timeout)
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
