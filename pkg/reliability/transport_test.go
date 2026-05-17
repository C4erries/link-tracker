package reliability_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sony/gobreaker/v2"
	"github.com/stretchr/testify/require"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

func baseConfig() reliability.Config {
	return reliability.Config{
		TimeoutMs: 200,
		Retry: reliability.RetryConfig{
			Attempts:          1,
			DelayMs:           10,
			Backoff:           reliability.BackoffConstant,
			RetryableStatuses: []int{500, 502, 503, 504, 429},
			LastErrorOnly:     true,
		},
		CircuitBreaker: reliability.CircuitBreakerConfig{Enabled: false},
	}
}

func mustGet(t *testing.T, client *http.Client, url string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	require.NoError(t, err)
	return client.Do(req)
}

func TestNewHTTPClient_BuildsWithDefaults(t *testing.T) {
	cfg := baseConfig()
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)
	require.NotNil(t, client)
	require.NotNil(t, client.Transport)
	require.Equal(t, time.Duration(0), client.Timeout)
}

// TC-1.1 Превышение времени ожидания
func TestTransport_Timeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusOK)
		case <-r.Context().Done():
		}
	}))
	defer server.Close()

	cfg := baseConfig()
	cfg.TimeoutMs = 100
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	start := time.Now()
	_, err = mustGet(t, client, server.URL)
	elapsed := time.Since(start)

	require.Error(t, err)
	require.ErrorIs(t, err, context.DeadlineExceeded, "expected DeadlineExceeded, got %v", err)
	require.Less(t, elapsed, 1*time.Second, "must abort before server responds")
}

// TC-2.1 Retry на 5xx
func TestTransport_Retry5xxThenSuccess(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := hits.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := baseConfig()
	cfg.Retry.Attempts = 3
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	resp, err := mustGet(t, client, server.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = io.Copy(io.Discard, resp.Body); _ = resp.Body.Close() })

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, int32(3), hits.Load())
}

// TC-2.2 Отсутствие Retry на 4xx
func TestTransport_NoRetryOn400(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	cfg := baseConfig()
	cfg.Retry.Attempts = 3
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	resp, err := mustGet(t, client, server.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = io.Copy(io.Discard, resp.Body); _ = resp.Body.Close() })

	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	require.Equal(t, int32(1), hits.Load())
}

// TC-2.3 Соблюдение интервала retry
func TestTransport_RetryConstantDelay(t *testing.T) {
	var (
		hits      atomic.Int32
		stamps    = make(chan time.Time, 4)
		serverURL string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		stamps <- time.Now()
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	serverURL = server.URL

	cfg := baseConfig()
	cfg.Retry.Attempts = 3
	cfg.Retry.DelayMs = 80
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	resp, err := mustGet(t, client, serverURL)
	if resp != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	require.Error(t, err)
	require.Equal(t, int32(3), hits.Load())

	close(stamps)
	got := make([]time.Time, 0, 3)
	for s := range stamps {
		got = append(got, s)
	}
	require.Len(t, got, 3)

	delay := time.Duration(cfg.Retry.DelayMs) * time.Millisecond
	tolerance := 80 * time.Millisecond
	for i := 1; i < len(got); i++ {
		gap := got[i].Sub(got[i-1])
		require.GreaterOrEqual(t, gap, delay-10*time.Millisecond, "attempt %d gap=%s", i, gap)
		require.LessOrEqual(t, gap, delay+tolerance, "attempt %d gap=%s", i, gap)
	}
}

func TestTransport_RetryExponentialBackoff(t *testing.T) {
	var (
		hits   atomic.Int32
		stamps = make(chan time.Time, 4)
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		stamps <- time.Now()
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cfg := baseConfig()
	cfg.Retry.Attempts = 4
	cfg.Retry.DelayMs = 50
	cfg.Retry.Backoff = reliability.BackoffExponential
	cfg.Retry.MaxDelayMs = 10_000
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	resp, err := mustGet(t, client, server.URL)
	if resp != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	require.Error(t, err)
	require.Equal(t, int32(4), hits.Load())

	close(stamps)
	got := make([]time.Time, 0, 4)
	for s := range stamps {
		got = append(got, s)
	}
	require.Len(t, got, 4)

	gaps := make([]time.Duration, 0, 3)
	for i := 1; i < len(got); i++ {
		gaps = append(gaps, got[i].Sub(got[i-1]))
	}

	// Каждый следующий интервал должен быть строго больше предыдущего —
	// это и отличает exponential от constant.
	for i := 1; i < len(gaps); i++ {
		require.Greater(t, gaps[i], gaps[i-1],
			"exponential backoff: gap[%d]=%s must exceed gap[%d]=%s", i, gaps[i], i-1, gaps[i-1])
	}
}

// TC-4.1 Переход в OPEN
func TestTransport_CircuitBreakerOpens(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cfg := baseConfig()
	cfg.Retry.Attempts = 1
	cfg.CircuitBreaker = reliability.CircuitBreakerConfig{
		Enabled:              true,
		Name:                 "test-cb-open",
		SlidingWindowMs:      1000,
		MinimumCalls:         5,
		FailureRateThreshold: 0.5,
		OpenStateTimeoutMs:   2000,
		HalfOpenMaxCalls:     1,
	}
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	for range cfg.CircuitBreaker.MinimumCalls {
		resp, _ := mustGet(t, client, server.URL)
		if resp != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
	}

	hitsBefore := hits.Load()
	_, err = mustGet(t, client, server.URL)
	require.Error(t, err)
	require.ErrorIs(t, err, gobreaker.ErrOpenState, "expected ErrOpenState, got %v", err)
	require.Equal(t, hitsBefore, hits.Load(), "no new server hits while CB open")
}

// TC-4.2 HALF-OPEN → CLOSED состояние
func TestTransport_CircuitBreakerHalfOpenToClosed(t *testing.T) {
	t.Parallel()
	var fail atomic.Bool
	fail.Store(true)
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := baseConfig()
	cfg.Retry.Attempts = 1
	cfg.CircuitBreaker = reliability.CircuitBreakerConfig{
		Enabled:              true,
		Name:                 "test-cb-half-open-closed",
		SlidingWindowMs:      1000,
		MinimumCalls:         3,
		FailureRateThreshold: 0.5,
		OpenStateTimeoutMs:   200,
		HalfOpenMaxCalls:     1,
	}
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	for range cfg.CircuitBreaker.MinimumCalls {
		resp, _ := mustGet(t, client, server.URL)
		if resp != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
	}

	_, err = mustGet(t, client, server.URL)
	require.ErrorIs(t, err, gobreaker.ErrOpenState)

	time.Sleep(time.Duration(cfg.CircuitBreaker.OpenStateTimeoutMs+50) * time.Millisecond)
	fail.Store(false)

	resp, err := mustGet(t, client, server.URL)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	resp, err = mustGet(t, client, server.URL)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

// TC-4.3 HALF-OPEN состояние
func TestTransport_CircuitBreakerHalfOpenToOpen(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cfg := baseConfig()
	cfg.Retry.Attempts = 1
	cfg.CircuitBreaker = reliability.CircuitBreakerConfig{
		Enabled:              true,
		Name:                 "test-cb-half-open-open",
		SlidingWindowMs:      1000,
		MinimumCalls:         3,
		FailureRateThreshold: 0.5,
		OpenStateTimeoutMs:   150,
		HalfOpenMaxCalls:     1,
	}
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	for range cfg.CircuitBreaker.MinimumCalls {
		resp, _ := mustGet(t, client, server.URL)
		if resp != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
	}

	_, err = mustGet(t, client, server.URL)
	require.ErrorIs(t, err, gobreaker.ErrOpenState)

	time.Sleep(time.Duration(cfg.CircuitBreaker.OpenStateTimeoutMs+50) * time.Millisecond)

	resp, _ := mustGet(t, client, server.URL)
	if resp != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}

	_, err = mustGet(t, client, server.URL)
	require.ErrorIs(t, err, gobreaker.ErrOpenState, "half-open probe failure must reopen breaker")
}

func TestTransport_RetryAfterHeaderRespected(t *testing.T) {
	const retryAfterSec = 1

	var hits atomic.Int32
	stamps := make(chan time.Time, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		stamps <- time.Now()
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfterSec))
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := baseConfig()
	cfg.Retry.Attempts = 2
	cfg.Retry.DelayMs = 10
	cfg.Retry.MaxDelayMs = 5000
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	resp, err := mustGet(t, client, server.URL)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	close(stamps)
	var got []time.Time
	for s := range stamps {
		got = append(got, s)
	}
	require.Len(t, got, 2)

	gap := got[1].Sub(got[0])
	require.GreaterOrEqual(t, gap, time.Duration(retryAfterSec)*time.Second-50*time.Millisecond,
		"retry must wait at least Retry-After seconds, got gap=%s", gap)
}

func TestTransport_CircuitBreakerDoesNotOpenOn429(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	cfg := baseConfig()
	cfg.Retry.Attempts = 1
	cfg.Retry.MaxDelayMs = 100
	cfg.CircuitBreaker = reliability.CircuitBreakerConfig{
		Enabled:              true,
		Name:                 "test-cb-429-no-trip",
		SlidingWindowMs:      2000,
		MinimumCalls:         3,
		FailureRateThreshold: 0.5,
		OpenStateTimeoutMs:   1000,
		HalfOpenMaxCalls:     1,
	}
	client, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	for range int(cfg.CircuitBreaker.MinimumCalls) + 5 {
		_, reqErr := mustGet(t, client, server.URL)
		require.NotEqual(t, gobreaker.ErrOpenState, reqErr,
			"circuit breaker must not open on 429, got: %v", reqErr)
		require.NotErrorIs(t, reqErr, gobreaker.ErrOpenState,
			"circuit breaker must not open on 429")
	}
}
