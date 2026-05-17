package summarizer_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/out/summarizer"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

const (
	testToken       = "test-api-key"
	testModelURI    = "gpt://test-folder/yandexgpt-lite"
	testPrompt      = "Summarize in 2 sentences"
	testTemperature = 0.3
	testThreshold   = 200
)

func newTestClient(t *testing.T, serverURL string) *summarizer.YandexClient {
	t.Helper()
	cfg := reliability.Config{
		TimeoutMs: 5000,
		Retry: reliability.RetryConfig{
			Attempts:          3,
			DelayMs:           10,
			Backoff:           reliability.BackoffConstant,
			MaxDelayMs:        100,
			RetryableStatuses: []int{429, 502, 503, 504},
		},
		CircuitBreaker: reliability.CircuitBreakerConfig{Enabled: false},
	}
	httpClient, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	return summarizer.New(httpClient, serverURL, testModelURI, testPrompt, testToken, testTemperature)
}

func makeSuccessResponse(text string) []byte {
	resp := map[string]any{
		"result": map[string]any{
			"alternatives": []map[string]any{
				{
					"message": map[string]string{"role": "assistant", "text": text},
					"status":  "ALTERNATIVE_STATUS_FINAL",
				},
			},
			"modelVersion": "1.0.0",
		},
	}
	b, _ := json.Marshal(resp)
	return b
}

func TestYandexClient_Summarize_HappyPath(t *testing.T) {
	wantSummary := "This is the summary."
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/foundationModels/v1/completion", r.URL.Path)
		assert.Equal(t, "Api-Key "+testToken, r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var req map[string]any
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, testModelURI, req["modelUri"])

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(makeSuccessResponse(wantSummary))
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	got, err := client.Summarize(context.Background(), "Some long text to summarize.", testThreshold)

	require.NoError(t, err)
	assert.Equal(t, wantSummary, got)
}

func TestYandexClient_Summarize_RetryOnTransient(t *testing.T) {
	var callCount atomic.Int32
	wantSummary := "Summary after retry."

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := callCount.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable) // 503 — retryable
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(makeSuccessResponse(wantSummary))
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	got, err := client.Summarize(context.Background(), "Some text.", testThreshold)

	require.NoError(t, err)
	assert.Equal(t, wantSummary, got)
	assert.EqualValues(t, 3, callCount.Load(), "expected exactly 3 attempts")
}

func TestYandexClient_Summarize_UnauthorizedIsPermanent(t *testing.T) {
	var callCount atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		callCount.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	_, err := client.Summarize(context.Background(), "Some text.", testThreshold)

	require.Error(t, err)
	require.ErrorIs(t, err, summarizer.ErrUnauthorized)
	assert.EqualValues(t, 1, callCount.Load(), "unauthorized must not be retried")
}

func TestYandexClient_Summarize_ForbiddenIsPermanent(t *testing.T) {
	var callCount atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		callCount.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	_, err := client.Summarize(context.Background(), "Some text.", testThreshold)

	require.Error(t, err)
	require.ErrorIs(t, err, summarizer.ErrUnauthorized)
	assert.EqualValues(t, 1, callCount.Load(), "forbidden must not be retried")
}

func TestYandexClient_Summarize_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write(makeSuccessResponse("too late"))
	}))
	defer srv.Close()

	cfg := reliability.Config{
		TimeoutMs: 50, // very short timeout
		Retry: reliability.RetryConfig{
			Attempts:          1,
			DelayMs:           10,
			Backoff:           reliability.BackoffConstant,
			MaxDelayMs:        100,
			RetryableStatuses: []int{},
		},
		CircuitBreaker: reliability.CircuitBreakerConfig{Enabled: false},
	}
	httpClient, err := reliability.NewHTTPClient(cfg, nil)
	require.NoError(t, err)

	client := summarizer.New(httpClient, srv.URL, testModelURI, testPrompt, testToken, testTemperature)
	_, err = client.Summarize(context.Background(), "Some text.", testThreshold)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "yandex summarizer: do request")
}

func TestYandexClient_Summarize_EmptyAlternatives(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := map[string]any{
			"result": map[string]any{
				"alternatives": []any{},
				"modelVersion": "1.0.0",
			},
		}
		b, _ := json.Marshal(resp)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	_, err := client.Summarize(context.Background(), "Some text.", testThreshold)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no alternatives")
}

func TestYandexClient_Summarize_MaxTokensFromThreshold(t *testing.T) {
	var capturedMaxTokens string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			CompletionOptions struct {
				MaxTokens string `json:"maxTokens"`
			} `json:"completionOptions"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		capturedMaxTokens = body.CompletionOptions.MaxTokens

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(makeSuccessResponse("ok"))
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	_, err := client.Summarize(context.Background(), "Some text.", 350)

	require.NoError(t, err)
	assert.Equal(t, "350", capturedMaxTokens)
}
