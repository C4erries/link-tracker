package response_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valkey-io/valkey-go"

	responsecache "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/cache/response"
)

func TestNewValidatesInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		client        valkey.Client
		ttl           time.Duration
		clientSideTTL time.Duration
		wantErr       error
	}{
		{
			name:    "nil client",
			ttl:     time.Second,
			wantErr: responsecache.ErrValkeyClientNil,
		},
		{
			name:    "zero ttl",
			client:  noopClient{},
			ttl:     0,
			wantErr: responsecache.ErrTTLNotPositive,
		},
		{
			name:    "negative ttl",
			client:  noopClient{},
			ttl:     -time.Second,
			wantErr: responsecache.ErrTTLNotPositive,
		},
		{
			name:          "negative client side ttl",
			client:        noopClient{},
			ttl:           time.Second,
			clientSideTTL: -time.Second,
			wantErr:       responsecache.ErrClientSideTTLInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := responsecache.New(tt.client, tt.ttl, tt.clientSideTTL)

			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestGetUsesConfiguredPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		clientSideTTL     time.Duration
		wantDoCalled      bool
		wantDoCacheCalled bool
	}{
		{
			name:              "without client side cache uses do",
			clientSideTTL:     0,
			wantDoCalled:      true,
			wantDoCacheCalled: false,
		},
		{
			name:              "with client side cache uses do cache",
			clientSideTTL:     time.Second,
			wantDoCalled:      false,
			wantDoCacheCalled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := &recordingClient{
				builderClient: newBuilderClient(t),
			}
			cache, err := responsecache.New(client, time.Minute, tt.clientSideTTL)
			require.NoError(t, err)

			_, _, _ = cache.Get(context.Background(), "links:{1}:response:/links")

			assert.Equal(t, tt.wantDoCalled, client.doCalled)
			assert.Equal(t, tt.wantDoCacheCalled, client.doCacheCalled)
		})
	}
}

type noopClient struct {
	valkey.Client
}

type recordingClient struct {
	valkey.Client
	builderClient valkey.Client
	doCalled      bool
	doCacheCalled bool
}

func (c *recordingClient) B() valkey.Builder {
	return c.builderClient.B()
}

func (c *recordingClient) Do(_ context.Context, _ valkey.Completed) valkey.ValkeyResult {
	c.doCalled = true
	return valkey.ValkeyResult{}
}

func (c *recordingClient) DoCache(_ context.Context, _ valkey.Cacheable, _ time.Duration) valkey.ValkeyResult {
	c.doCacheCalled = true
	return valkey.ValkeyResult{}
}

func newBuilderClient(t *testing.T) valkey.Client {
	t.Helper()

	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:       []string{"127.0.0.1:1"},
		ForceSingleClient: true,
		DisableCache:      true,
	})
	require.Error(t, err)
	require.NotNil(t, client)

	return client
}
