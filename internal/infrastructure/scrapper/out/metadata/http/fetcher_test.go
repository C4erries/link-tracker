package metadatahttp_test

import (
	"context"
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
