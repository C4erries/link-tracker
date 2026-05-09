package di

import (
	"context"
	"fmt"
	"time"

	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
)

func checkSchemaRegistryDependency(kafkaCfg *config.BotKafkaConfig) error {
	timeout := time.Duration(kafkaCfg.DialTimeoutSec) * time.Second

	checker, err := contractsavro.NewSchemaRegistryClient(kafkaCfg.SchemaRegistryURL, timeout)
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
