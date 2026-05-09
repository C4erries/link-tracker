package di

import (
	"fmt"
	"time"

	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	metadatahttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/metadata/http"
)

type scrapperMetadataFetcher interface {
	appports.LinkMetadataFetcher
	appports.LinkChangeObserver
}

func newMetadataFetcher(cfg *config.Config) (scrapperMetadataFetcher, error) {
	fetcher, err := metadatahttp.NewFetcher(metadatahttp.Config{
		GitHubBaseURL:        cfg.Metadata.GitHub.BaseURL,
		GitHubToken:          cfg.Metadata.GitHub.Token,
		StackOverflowBaseURL: cfg.Metadata.StackOverflow.BaseURL,
	}, time.Duration(cfg.Metadata.TimeoutSec)*time.Second)
	if err != nil {
		return nil, fmt.Errorf("create metadata fetcher: %w", err)
	}

	return fetcher, nil
}
