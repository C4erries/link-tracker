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

func TestFetcherObserveChangesStackOverflow(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "stackoverflow", r.URL.Query().Get("site"))
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/questions/42":
			_, _ = w.Write([]byte(`{"items":[{"title":"How to Go?"}]}`))
		case "/questions/42/answers":
			assert.Equal(t, "creation", r.URL.Query().Get("sort"))
			assert.Equal(t, "asc", r.URL.Query().Get("order"))
			assert.Equal(t, "100", r.URL.Query().Get("pagesize"))
			assert.Equal(t, "withbody", r.URL.Query().Get("filter"))
			assert.NotEmpty(t, r.URL.Query().Get("fromdate"))

			_, _ = w.Write([]byte(`{
				"items":[
					{
						"answer_id":501,
						"creation_date":1760000100,
						"body":"<p>Hello <b>world</b></p>",
						"owner":{"display_name":"Alice"}
					}
				]
			}`))
		case "/questions/42/comments":
			assert.Equal(t, "creation", r.URL.Query().Get("sort"))
			assert.Equal(t, "asc", r.URL.Query().Get("order"))
			assert.Equal(t, "100", r.URL.Query().Get("pagesize"))
			assert.Equal(t, "withbody", r.URL.Query().Get("filter"))
			assert.NotEmpty(t, r.URL.Query().Get("fromdate"))

			_, _ = w.Write([]byte(`{
				"items":[
					{
						"comment_id":601,
						"creation_date":1760000200,
						"body":"<p>Nice &amp; neat</p>",
						"owner":{"display_name":"Bob"}
					}
				]
			}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{
		GitHubBaseURL:        server.URL,
		StackOverflowBaseURL: server.URL,
	}, time.Second)
	require.NoError(t, err)

	observation, err := fetcher.ObserveChanges(context.Background(), &domain.TrackedLink{
		URL:                   "https://stackoverflow.com/questions/42/title",
		Source:                domain.LinkSourceStackOverflowQuestion,
		LastObservedUpdatedAt: time.Unix(1760000000, 0).UTC(),
	})
	require.NoError(t, err)
	require.Len(t, observation.Changes, 2)

	assert.Equal(t, time.Unix(1760000200, 0).UTC(), observation.ObservedAt)

	assert.Equal(t, domain.LinkChangeKindAnswer, observation.Changes[0].Kind)
	assert.Equal(t, "How to Go?", observation.Changes[0].Title)
	assert.Equal(t, "Alice", observation.Changes[0].Author)
	assert.Equal(t, "Hello world", observation.Changes[0].Preview)
	assert.Equal(t, "https://stackoverflow.com/a/501", observation.Changes[0].URL)

	assert.Equal(t, domain.LinkChangeKindComment, observation.Changes[1].Kind)
	assert.Equal(t, "How to Go?", observation.Changes[1].Title)
	assert.Equal(t, "Bob", observation.Changes[1].Author)
	assert.Equal(t, "Nice & neat", observation.Changes[1].Preview)
	assert.Equal(t, "https://stackoverflow.com/questions/42/title#comment601_42", observation.Changes[1].URL)
}
