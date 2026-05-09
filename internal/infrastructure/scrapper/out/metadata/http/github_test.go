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

func TestFetcherObserveChangesGitHub(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/repos/user/repo/issues", r.URL.Path)
		assert.Equal(t, "all", r.URL.Query().Get("state"))
		assert.Equal(t, "created", r.URL.Query().Get("sort"))
		assert.Equal(t, "desc", r.URL.Query().Get("direction"))
		assert.Equal(t, "100", r.URL.Query().Get("per_page"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"html_url":"https://github.com/user/repo/pull/2",
				"title":"New PR",
				"body":"  PR body  ",
				"created_at":"2026-03-10T12:30:00Z",
				"user":{"login":"reviewer"},
				"pull_request":{"url":"https://api.github.com/repos/user/repo/pulls/2"}
			},
			{
				"html_url":"https://github.com/user/repo/issues/1",
				"title":"New Issue",
				"body":"Issue body",
				"created_at":"2026-03-10T11:00:00Z",
				"user":{"login":"octocat"}
			},
			{
				"html_url":"https://github.com/user/repo/issues/0",
				"title":"Old Issue",
				"body":"Old body",
				"created_at":"2026-03-10T09:00:00Z",
				"user":{"login":"old"}
			}
		]`))
	}))
	defer server.Close()

	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{
		GitHubBaseURL:        server.URL,
		StackOverflowBaseURL: server.URL,
	}, time.Second)
	require.NoError(t, err)

	observation, err := fetcher.ObserveChanges(context.Background(), &domain.TrackedLink{
		URL:                   "https://github.com/user/repo",
		Source:                domain.LinkSourceGithubRepo,
		LastObservedUpdatedAt: time.Date(2026, 3, 10, 10, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.Len(t, observation.Changes, 2)

	assert.Equal(t, time.Date(2026, 3, 10, 12, 30, 0, 0, time.UTC), observation.ObservedAt)

	assert.Equal(t, domain.LinkChangeKindIssue, observation.Changes[0].Kind)
	assert.Equal(t, "New Issue", observation.Changes[0].Title)
	assert.Equal(t, "octocat", observation.Changes[0].Author)
	assert.Equal(t, "Issue body", observation.Changes[0].Preview)
	assert.Equal(t, "https://github.com/user/repo/issues/1", observation.Changes[0].URL)

	assert.Equal(t, domain.LinkChangeKindPullRequest, observation.Changes[1].Kind)
	assert.Equal(t, "New PR", observation.Changes[1].Title)
	assert.Equal(t, "reviewer", observation.Changes[1].Author)
	assert.Equal(t, "PR body", observation.Changes[1].Preview)
	assert.Equal(t, "https://github.com/user/repo/pull/2", observation.Changes[1].URL)
}
