package metadatahttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	metadatahttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/metadata/http"
)

func TestFetcherFetchLastUpdatedAtGitHub(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/repos/user/repo", r.URL.Path)
		assert.Equal(t, "application/vnd.github+json", r.Header.Get("Accept"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"updated_at":"2026-03-10T12:00:00Z"}`))
	}))
	defer server.Close()

	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{
		GitHubBaseURL:        server.URL,
		StackOverflowBaseURL: server.URL,
	}, time.Second)
	require.NoError(t, err)

	updatedAt, err := fetcher.FetchLastUpdatedAt(context.Background(), domain.TrackedLink{
		URL:    "https://github.com/user/repo",
		Source: domain.LinkSourceGithubRepo,
	})
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC), updatedAt)
}

func TestFetcherFetchLastUpdatedAtGitHubUnexpectedStatus(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"message":"rate limited"}`))
	}))
	defer server.Close()

	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{
		GitHubBaseURL:        server.URL,
		StackOverflowBaseURL: server.URL,
	}, time.Second)
	require.NoError(t, err)

	_, err = fetcher.FetchLastUpdatedAt(context.Background(), domain.TrackedLink{
		URL:    "https://github.com/user/repo",
		Source: domain.LinkSourceGithubRepo,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, metadatahttp.ErrUnexpectedStatus)
}
