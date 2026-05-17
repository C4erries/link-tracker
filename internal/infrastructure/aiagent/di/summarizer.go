package di

import (
	"fmt"
	"log/slog"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	appsummarizer "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/summarizer"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	infrasummarizer "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/out/summarizer"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

// newSummarizer builds the chain: YandexClient -> CachedSummarizer -Ю PassthroughFallbackSummarizer
func newSummarizer(
	cfg config.SummarizationConfig,
	relCfg reliability.Config,
	cache ports.SummaryCache,
	logger *slog.Logger,
) (ports.Summarizer, error) {
	httpClient, err := reliability.NewHTTPClient(relCfg, nil)
	if err != nil {
		return nil, fmt.Errorf("create reliability http client for summarizer: %w", err)
	}

	yandex := infrasummarizer.New(
		httpClient,
		cfg.Yandex.BaseURL,
		cfg.Yandex.ModelURI,
		cfg.Prompt,
		cfg.Yandex.Token,
		cfg.Yandex.Temperature,
	)

	keyPrefix := cfg.Yandex.ModelURI + "|" + cfg.Prompt
	cached := appsummarizer.NewCachedSummarizer(yandex, cache, keyPrefix)

	fallback := appsummarizer.NewPassthroughFallbackSummarizer(
		cached,
		logger.With(slog.String("component", "summarizer_fallback")),
		nil,
	)

	return fallback, nil
}
