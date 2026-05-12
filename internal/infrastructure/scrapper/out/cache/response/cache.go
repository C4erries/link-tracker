package response

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"
)

var (
	ErrValkeyClientNil      = errors.New("valkey client is nil")
	ErrTTLNotPositive       = errors.New("response cache ttl must be greater than zero")
	ErrClientSideTTLInvalid = errors.New("response cache client side ttl must not be negative")
)

type Cache struct {
	client        valkey.Client
	ttl           time.Duration
	clientSideTTL time.Duration
}

func New(client valkey.Client, ttl, clientSideTTL time.Duration) (*Cache, error) {
	if client == nil {
		return nil, ErrValkeyClientNil
	}

	if ttl <= 0 {
		return nil, ErrTTLNotPositive
	}

	if clientSideTTL < 0 {
		return nil, ErrClientSideTTLInvalid
	}

	return &Cache{
		client:        client,
		ttl:           ttl,
		clientSideTTL: clientSideTTL,
	}, nil
}

func (c *Cache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	var result valkey.ValkeyResult
	if c.clientSideTTL > 0 {
		result = c.client.DoCache(
			ctx,
			c.client.B().Get().Key(key).Cache(),
			c.clientSideTTL,
		)
	} else {
		result = c.client.Do(ctx, c.client.B().Get().Key(key).Build())
	}

	value, err := result.AsBytes()
	if err != nil {
		if valkey.IsValkeyNil(err) {
			return nil, false, nil
		}

		return nil, false, fmt.Errorf("get cached response: %w", err)
	}

	return value, true, nil
}

func (c *Cache) Set(ctx context.Context, chatID int64, key string, body []byte) error {
	results := c.client.DoMulti(
		ctx,
		c.client.B().
			Sadd().
			Key(indexKey(chatID)).
			Member(key).
			Build(),
		c.client.B().
			Set().
			Key(key).
			Value(valkey.BinaryString(body)).
			Ex(c.ttl).
			Build(),
		c.client.B().
			Expire().
			Key(indexKey(chatID)).
			Seconds(int64(c.ttl/time.Second)).
			Build(),
	)

	for _, result := range results {
		if err := result.Error(); err != nil {
			return fmt.Errorf("set cached response: %w", err)
		}
	}

	return nil
}

func (c *Cache) Delete(ctx context.Context, chatID int64) error {
	keyIndex := indexKey(chatID)

	keys, err := c.client.Do(ctx, c.client.B().Smembers().Key(keyIndex).Build()).AsStrSlice()
	if err != nil && !valkey.IsValkeyNil(err) {
		return fmt.Errorf("list cached response keys: %w", err)
	}

	keys = append(keys, keyIndex)

	err = c.client.Do(ctx, c.client.B().Del().Key(keys...).Build()).Error()
	if err != nil {
		return fmt.Errorf("delete cached response: %w", err)
	}

	return nil
}

func (c *Cache) Close() {
	c.client.Close()
}

func indexKey(chatID int64) string {
	return "links:{" + strconv.FormatInt(chatID, 10) + "}:keys"
}
