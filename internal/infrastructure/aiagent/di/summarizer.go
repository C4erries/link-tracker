package di

import (
	"context"
	"fmt"
	"log/slog"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	appsummarizer "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/summarizer"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/summarizer"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	summarizergem "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/out/summarizer/gemini"
	summarizeryandex "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/out/summarizer/yandex"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

// newSummarizer builds the chain: <provider client> -> CachedSummarizer -Ю PassthroughFallbackSummarizer.
// The concrete provider (Yandex or Gemini) is selected via cfg.Provider
func newSummarizer(
	ctx context.Context,
	cfg config.SummarizationConfig,
	relCfg reliability.Config,
	cache ports.SummaryCache,
	logger *slog.Logger,
) (ports.Summarizer, error) {
	if cfg.Provider == config.ProviderTruncate {
		return summarizer.TruncateSummarizer{}, nil
	}

	var (
		inner     ports.Summarizer
		keyPrefix string
	)

	switch cfg.Provider {
	case config.ProviderYandex:
		httpClient, err := reliability.NewHTTPClient(relCfg, nil)
		if err != nil {
			return nil, fmt.Errorf("create reliability http client for yandex summarizer: %w", err)
		}

		inner = summarizeryandex.New(
			httpClient,
			cfg.Yandex.BaseURL,
			cfg.Yandex.ModelURI,
			cfg.Prompt,
			cfg.Yandex.Token,
			cfg.Yandex.Temperature,
		)
		keyPrefix = cfg.Yandex.ModelURI + "|" + cfg.Prompt
	case config.ProviderGemini:
		gemini, err := summarizergem.New(
			ctx,
			cfg.Gemini.BaseURL,
			cfg.Gemini.Model,
			cfg.Prompt,
			cfg.Gemini.Token,
			cfg.Gemini.Temperature,
		)
		if err != nil {
			return nil, fmt.Errorf("create gemini summarizer client: %w", err)
		}

		inner = gemini
		keyPrefix = "gemini:" + cfg.Gemini.Model + "|" + cfg.Prompt
	default:
		return nil, fmt.Errorf("unsupported summarization provider: %q", cfg.Provider)
	}

	cached := appsummarizer.NewCachedSummarizer(inner, cache, keyPrefix)

	fallback := appsummarizer.NewPassthroughFallbackSummarizer(
		cached,
		logger.With(slog.String("component", "summarizer_fallback")),
		nil,
	)

	return fallback, nil
}
