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

func TestFetcherFetchLastUpdatedAtStackOverflow(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/questions/42", r.URL.Path)
		assert.Equal(t, "stackoverflow", r.URL.Query().Get("site"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"last_activity_date":1760000000}]}`))
	}))
	defer server.Close()

	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{
		GitHubBaseURL:        server.URL,
		StackOverflowBaseURL: server.URL,
	}, time.Second)
	require.NoError(t, err)

	updatedAt, err := fetcher.FetchLastUpdatedAt(context.Background(), domain.TrackedLink{
		URL:    "https://stackoverflow.com/questions/42/title",
		Source: domain.LinkSourceStackOverflowQuestion,
	})
	require.NoError(t, err)
	assert.Equal(t, time.Unix(1760000000, 0).UTC(), updatedAt)
}

func TestFetcherFetchLastUpdatedAtStackOverflowInvalidBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"last_activity_date":"oops"}]}`))
	}))
	defer server.Close()

	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{
		GitHubBaseURL:        server.URL,
		StackOverflowBaseURL: server.URL,
	}, time.Second)
	require.NoError(t, err)

	_, err = fetcher.FetchLastUpdatedAt(context.Background(), domain.TrackedLink{
		URL:    "https://stackoverflow.com/questions/42/title",
		Source: domain.LinkSourceStackOverflowQuestion,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, metadatahttp.ErrInvalidResponse)
}
