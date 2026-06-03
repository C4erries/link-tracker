package di

import (
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	metadatahttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/metadata/http"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

func newMetadataFetcher(cfg *config.Config) (*metadatahttp.Fetcher, error) {
	httpClient, err := reliability.NewHTTPClient(cfg.Reliability, nil)
	if err != nil {
		return nil, fmt.Errorf("create metadata reliability http client: %w", err)
	}

	fetcher, err := metadatahttp.NewFetcherWithHTTPClient(metadatahttp.Config{
		GitHubBaseURL:        cfg.Metadata.GitHub.BaseURL,
		GitHubToken:          cfg.Metadata.GitHub.Token,
		StackOverflowBaseURL: cfg.Metadata.StackOverflow.BaseURL,
	}, httpClient)
	if err != nil {
		return nil, fmt.Errorf("create metadata fetcher: %w", err)
	}

	return fetcher, nil
}
