package metadatahttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	metadatahttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/metadata/http"
)

func TestNewFetcher(t *testing.T) {
	t.Parallel()

	_, err := metadatahttp.NewFetcher(metadatahttp.Config{GitHubBaseURL: "://"}, time.Second)
	require.Error(t, err)
	assert.ErrorIs(t, err, metadatahttp.ErrGitHubBaseURLInvalid)
}

func TestFetcherFetchLastUpdatedAtUnsupportedSource(t *testing.T) {
	t.Parallel()

	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{}, time.Second)
	require.NoError(t, err)

	_, err = fetcher.FetchLastUpdatedAt(context.Background(), domain.TrackedLink{
		URL:    "https://example.com/anything",
		Source: domain.LinkSourceUnknown,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ports.ErrLinkUnsupportedSource)
}

func TestFetcherObserveChangesUnsupportedSource(t *testing.T) {
	t.Parallel()

	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{}, time.Second)
	require.NoError(t, err)

	link := &domain.TrackedLink{
		URL:    "https://example.com/anything",
		Source: domain.LinkSourceUnknown,
	}
	_, err = fetcher.ObserveChanges(context.Background(), link)
	require.Error(t, err)
	assert.ErrorIs(t, err, ports.ErrLinkUnsupportedSource)
}

func TestFetcherObserveChangesUnexpectedStatus(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		link *domain.TrackedLink
	}{
		{
			name: "github",
			link: &domain.TrackedLink{
				URL:    "https://github.com/user/repo",
				Source: domain.LinkSourceGithubRepo,
			},
		},
		{
			name: "stackoverflow",
			link: &domain.TrackedLink{
				URL:    "https://stackoverflow.com/questions/42/title",
				Source: domain.LinkSourceStackOverflowQuestion,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"temporary unavailable"}`))
			}))
			defer server.Close()

			fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{
				GitHubBaseURL:        server.URL,
				StackOverflowBaseURL: server.URL,
			}, time.Second)
			require.NoError(t, err)

			_, err = fetcher.ObserveChanges(context.Background(), tc.link)
			require.Error(t, err)
			assert.ErrorIs(t, err, metadatahttp.ErrUnexpectedStatus)
		})
	}
}
