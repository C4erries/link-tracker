package di

import (
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	kafkaout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/out/kafka"
)

func newOutgoingKafka(cfg config.KafkaOutConfig) (*kafkaout.Publisher, error) {
	publisher, err := kafkaout.NewPublisher(&cfg)
	if err != nil {
		return nil, fmt.Errorf("create processed update kafka publisher: %w", err)
	}

	return publisher, nil
}
