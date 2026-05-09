package di

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	botfallback "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/fallback"
	botgrpc "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/grpc"
	bothttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/http"
	botkafka "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/kafka"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

type botSenderDependencies struct {
	sender  appports.LinkUpdateSender
	closeFn func() error
}

func newBotSenderDependencies(
	logger *slog.Logger,
	cfg *config.Config,
	repository scrapperRepository,
) (botSenderDependencies, error) {
	timeout := time.Duration(cfg.Bot.Notifications.TimeoutSec) * time.Second

	switch cfg.Bot.Notifications.Transport {
	case config.TransportHTTP:
		httpClient, err := reliability.NewHTTPClient(cfg.Reliability, nil)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot reliability http client: %w", err)
		}

		httpSender, err := bothttp.NewSenderWithHTTPClient(cfg.Bot.Notifications.HTTP.BaseURL, httpClient)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot http sender: %w", err)
		}

		if !cfg.Bot.Notifications.HTTP.Fallback.KafkaEnabled {
			return botSenderDependencies{sender: httpSender}, nil
		}

		if err = checkSchemaRegistryDependency(&cfg.Bot.Notifications.Kafka, cfg.Reliability); err != nil {
			return botSenderDependencies{}, fmt.Errorf("check schema registry dependency for fallback: %w", err)
		}

		kafkaSender, err := botkafka.NewSender(&cfg.Bot.Notifications.Kafka)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot kafka fallback sender: %w", err)
		}

		fallbackSender, err := botfallback.NewSender(httpSender, kafkaSender, reliability.IsTransportError, logger)
		if err != nil {
			_ = kafkaSender.Close()
			return botSenderDependencies{}, fmt.Errorf("create bot fallback sender: %w", err)
		}

		return botSenderDependencies{
			sender: fallbackSender,
			closeFn: func() error {
				return kafkaSender.Close()
			},
		}, nil
	case config.TransportGRPC:
		grpcSender, err := botgrpc.NewSender(cfg.Bot.Notifications.GRPC.Target, timeout)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot grpc sender: %w", err)
		}

		return botSenderDependencies{
			sender: grpcSender,
			closeFn: func() error {
				return grpcSender.Close()
			},
		}, nil
	case config.TransportKafka:
		if err := checkSchemaRegistryDependency(&cfg.Bot.Notifications.Kafka, cfg.Reliability); err != nil {
			return botSenderDependencies{}, fmt.Errorf("check schema registry dependency: %w", err)
		}

		kafkaSender, err := botkafka.NewSender(&cfg.Bot.Notifications.Kafka)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot kafka sender: %w", err)
		}

		return botSenderDependencies{
			sender: kafkaSender,
			closeFn: func() error {
				return kafkaSender.Close()
			},
		}, nil
	case config.TransportOutbox:
		outboxSender, ok := repository.(appports.LinkUpdateSender)
		if !ok {
			return botSenderDependencies{}, errors.New("outbox notifications require outbox-capable repository")
		}

		return botSenderDependencies{sender: outboxSender}, nil
	default:
		return botSenderDependencies{}, fmt.Errorf(
			"unsupported bot notifications transport: %s",
			cfg.Bot.Notifications.Transport,
		)
	}
}
