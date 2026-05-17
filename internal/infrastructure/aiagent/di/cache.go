package di

import (
	"fmt"
	"time"

	"github.com/valkey-io/valkey-go"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	aicache "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/out/cache"
)

func newSummaryCache(cfg config.CacheConfig) (ports.SummaryCache, func() error, error) {
	if !cfg.Enabled {
		return aicache.NoopCache{}, func() error { return nil }, nil
	}

	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: cfg.Valkey.Addrs,
		Password:    cfg.Valkey.Password,
		ShuffleInit: true,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create valkey client: %w", err)
	}

	ttl := time.Duration(cfg.Valkey.TTLSec) * time.Second

	cache, err := aicache.NewValkeyCache(client, ttl)
	if err != nil {
		client.Close()
		return nil, nil, fmt.Errorf("create valkey summary cache: %w", err)
	}

	closeFn := func() error {
		client.Close()
		return nil
	}

	return cache, closeFn, nil
}
