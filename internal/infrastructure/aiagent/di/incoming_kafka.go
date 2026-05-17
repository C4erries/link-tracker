package di

import (
	"fmt"
	"log/slog"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	kafkain "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/in/kafka"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/kafkaconsumer"
)

func newIncomingKafka(
	cfg config.KafkaInConfig,
	logger *slog.Logger,
	handler *command.ProcessRawUpdateHandler,
) (*kafkaconsumer.Consumer[contracts.RawLinkUpdateEvent], error) {
	consumer, err := kafkain.NewConsumer(&cfg, logger, handler)
	if err != nil {
		return nil, fmt.Errorf("create raw update kafka consumer: %w", err)
	}

	return consumer, nil
}
