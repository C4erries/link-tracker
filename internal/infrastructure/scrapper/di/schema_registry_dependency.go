package di

import (
	"context"
	"fmt"
	"time"

	contractsavro "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts/avro"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

func checkSchemaRegistryDependency(kafkaCfg *config.BotKafkaConfig, relCfg reliability.Config) error {
	timeout := time.Duration(kafkaCfg.DialTimeoutSec) * time.Second

	httpClient, err := reliability.NewHTTPClient(relCfg, nil)
	if err != nil {
		return fmt.Errorf("create schema registry reliability http client: %w", err)
	}

	checker, err := contractsavro.NewSchemaRegistryClientWithHTTPClient(kafkaCfg.SchemaRegistryURL, httpClient)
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
