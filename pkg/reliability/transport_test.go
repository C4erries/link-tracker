package reliability_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

func TestNewHTTPClient_BuildsWithDefaults(t *testing.T) {
	cfg := reliability.Config{
		TimeoutMs: 100,
		Retry: reliability.RetryConfig{
			Attempts: 1,
			DelayMs:  10,
			Backoff:  reliability.BackoffConstant,
		},
		CircuitBreaker: reliability.CircuitBreakerConfig{Enabled: false},
	}
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)
	require.NotNil(t, client)
	require.NotNil(t, client.Transport)
}
