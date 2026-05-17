package di

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	aiagent "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/aiagent/kafka"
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

// multicastSender fans out SendLinkUpdate both primary and secondary senders
// Secndary (agent) failures are logged and do not block the primary path
type multicastSender struct {
	primary   appports.LinkUpdateSender
	secondary appports.LinkUpdateSender
	logger    *slog.Logger
}

func (m *multicastSender) SendLinkUpdate(ctx context.Context, update appports.LinkUpdate) error {
	if err := m.secondary.SendLinkUpdate(ctx, update); err != nil {
		m.logger.Error("ai-agent sender failed (best-effort)", "error", err)
	}

	if err := m.primary.SendLinkUpdate(ctx, update); err != nil {
		return fmt.Errorf("primary sender: %w", err)
	}

	return nil
}

func wrapWithAIAgentSender(
	logger *slog.Logger,
	cfg *config.AIAgentConfig,
	primary appports.LinkUpdateSender,
	primaryCloseFn func() error,
) (botSenderDependencies, error) {
	if !cfg.Enabled {
		return botSenderDependencies{sender: primary, closeFn: primaryCloseFn}, nil
	}

	aiSender, err := aiagent.NewSender(cfg)
	if err != nil {
		return botSenderDependencies{}, fmt.Errorf("create ai-agent kafka sender: %w", err)
	}

	return botSenderDependencies{
		sender: &multicastSender{
			primary:   primary,
			secondary: aiSender,
			logger:    logger,
		},
		closeFn: func() error {
			return errors.Join(primaryCloseFn(), aiSender.Close())
		},
	}, nil
}

func newBotSenderDependencies(
	logger *slog.Logger,
	cfg *config.Config,
	repository scrapperRepository,
) (botSenderDependencies, error) {
	primaryDeps, err := newPrimaryBotSenderDeps(logger, cfg, repository)
	if err != nil {
		return botSenderDependencies{}, err
	}

	return wrapWithAIAgentSender(logger, &cfg.AIAgent, primaryDeps.sender, primaryDeps.closeFn)
}

func newPrimaryBotSenderDeps(
	logger *slog.Logger,
	cfg *config.Config,
	repository scrapperRepository,
) (botSenderDependencies, error) {
	timeout := time.Duration(cfg.Bot.Notifications.TimeoutSec) * time.Second

	switch cfg.Bot.Notifications.Transport {
	case config.TransportHTTP:
		return newHTTPBotSenderDeps(logger, cfg)
	case config.TransportGRPC:
		grpcSender, err := botgrpc.NewSender(cfg.Bot.Notifications.GRPC.Target, timeout)
		if err != nil {
			return botSenderDependencies{}, fmt.Errorf("create bot grpc sender: %w", err)
		}

		return botSenderDependencies{
			sender:  grpcSender,
			closeFn: grpcSender.Close,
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
			sender:  kafkaSender,
			closeFn: kafkaSender.Close,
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

func newHTTPBotSenderDeps(logger *slog.Logger, cfg *config.Config) (botSenderDependencies, error) {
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
		sender:  fallbackSender,
		closeFn: kafkaSender.Close,
	}, nil
}
