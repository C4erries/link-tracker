package di

import (
	"fmt"
	"time"

	"github.com/valkey-io/valkey-go"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http"
	responsecache "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/cache/response"
)

func newResponseCache(cfg *config.CacheConfig) (httpin.ResponseCache, func() error, error) {
	if !cfg.Enabled {
		return nil, func() error { return nil }, nil
	}

	clientSideTTL := time.Duration(cfg.Valkey.ClientSide.TTLSec) * time.Second
	if !cfg.Valkey.ClientSide.Enabled {
		clientSideTTL = 0
	}

	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:  cfg.Valkey.Addrs,
		Password:     cfg.Valkey.Password,
		ShuffleInit:  true,
		DisableCache: clientSideTTL <= 0,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create valkey client: %w", err)
	}

	cache, err := responsecache.New(
		client,
		time.Duration(cfg.Valkey.TTLSec)*time.Second,
		clientSideTTL,
	)
	if err != nil {
		client.Close()
		return nil, nil, fmt.Errorf("create response cache: %w", err)
	}

	return cache, closeToError(cache.Close), nil
}
