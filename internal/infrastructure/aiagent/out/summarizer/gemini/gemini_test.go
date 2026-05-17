package gemini_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/out/summarizer/gemini"
)

const (
	testToken       = "test-api-key"
	testModel       = "gemini-2.5-flash-lite"
	testPrompt      = "Summarize in 2 sentences"
	testTemperature = 0.3
	testThreshold   = 200
)

func makeSuccessResponse(text string) []byte {
	resp := map[string]any{
		"candidates": []map[string]any{
			{
				"content": map[string]any{
					"parts": []map[string]string{{"text": text}},
					"role":  "model",
				},
				"finishReason": "STOP",
			},
		},
	}
	b, _ := json.Marshal(resp)
	return b
}

func newTestClient(t *testing.T, serverURL string) *gemini.Client {
	t.Helper()
	client, err := gemini.New(context.Background(), serverURL, testModel, testPrompt, testToken, testTemperature)
	require.NoError(t, err)
	return client
}

func TestGeminiClient_Summarize_HappyPath(t *testing.T) {
	wantSummary := "Gemini summary."
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Contains(t, r.URL.Path, "/v1beta/models/"+testModel)
		assert.Contains(t, r.URL.Path, ":generateContent")

		body, _ := io.ReadAll(r.Body)
		assert.Contains(t, string(body), testPrompt)
		assert.Contains(t, string(body), "Some long text to summarize.")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(makeSuccessResponse(wantSummary))
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	got, err := client.Summarize(context.Background(), "Some long text to summarize.", testThreshold)

	require.NoError(t, err)
	assert.Equal(t, wantSummary, got)
}

func TestGeminiClient_Summarize_Unauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":401,"message":"unauthorized"}}`))
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	_, err := client.Summarize(context.Background(), "Some text.", testThreshold)

	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "gemini summarizer")
}

func TestGeminiClient_Summarize_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"oops"}}`))
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	_, err := client.Summarize(context.Background(), "Some text.", testThreshold)

	require.Error(t, err)
}

func TestGeminiClient_Summarize_EmptyCandidates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[]}`))
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	_, err := client.Summarize(context.Background(), "Some text.", testThreshold)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty response")
}

func TestGeminiClient_Summarize_MaxOutputTokensFromThreshold(t *testing.T) {
	var capturedMaxTokens float64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			GenerationConfig struct {
				MaxOutputTokens float64 `json:"maxOutputTokens"`
			} `json:"generationConfig"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		capturedMaxTokens = body.GenerationConfig.MaxOutputTokens

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(makeSuccessResponse("ok"))
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	_, err := client.Summarize(context.Background(), "Some text.", 350)

	require.NoError(t, err)
	assert.InDelta(t, float64(350), capturedMaxTokens, 0)
}
