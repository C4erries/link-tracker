package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/valkey-io/valkey-go"
)

var (
	ErrValkeyClientNil = errors.New("summary cache: valkey client is nil")
	ErrTTLNotPositive  = errors.New("summary cache: ttl must be greater than zero")
)

type ValkeyCache struct {
	client valkey.Client
	ttl    time.Duration
}

func NewValkeyCache(client valkey.Client, ttl time.Duration) (*ValkeyCache, error) {
	if client == nil {
		return nil, ErrValkeyClientNil
	}

	if ttl <= 0 {
		return nil, ErrTTLNotPositive
	}

	return &ValkeyCache{client: client, ttl: ttl}, nil
}

func (c *ValkeyCache) Get(ctx context.Context, key string) (string, bool, error) {
	result := c.client.Do(ctx, c.client.B().Get().Key(key).Build())

	value, err := result.ToString()
	if err != nil {
		if valkey.IsValkeyNil(err) {
			return "", false, nil
		}

		return "", false, fmt.Errorf("summary cache get: %w", err)
	}

	return value, true, nil
}

func (c *ValkeyCache) Put(ctx context.Context, key, value string) error {
	err := c.client.Do(
		ctx,
		c.client.B().Set().Key(key).Value(value).Ex(c.ttl).Build(),
	).Error()
	if err != nil {
		return fmt.Errorf("summary cache put: %w", err)
	}

	return nil
}
