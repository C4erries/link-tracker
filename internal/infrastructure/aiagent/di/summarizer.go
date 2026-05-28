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

func newSummarizerRouter(
	ctx context.Context,
	cfg config.SummarizationConfig,
	relCfg reliability.Config,
	cache ports.SummaryCache,
	logger *slog.Logger,
) (*appsummarizer.Router, error) {
	fallback, err := newSourceSummarizer(ctx, cfg.Default, cfg, relCfg, cache, logger)
	if err != nil {
		return nil, fmt.Errorf("build default summarizer: %w", err)
	}

	bySource := make(map[string]ports.Summarizer, len(cfg.Sources))
	for source, entry := range cfg.Sources {
		var s ports.Summarizer
		s, err = newSourceSummarizer(ctx, entry, cfg, relCfg, cache, logger)
		if err != nil {
			return nil, fmt.Errorf("build summarizer for source %q: %w", source, err)
		}
		bySource[source] = s
	}

	return appsummarizer.NewRouter(bySource, fallback), nil
}

func newSourceSummarizer(
	ctx context.Context,
	entry config.SourceSummarizerConfig,
	shared config.SummarizationConfig,
	relCfg reliability.Config,
	cache ports.SummaryCache,
	logger *slog.Logger,
) (ports.Summarizer, error) {
	var (
		inner     ports.Summarizer
		keyPrefix string
	)

	switch entry.Provider {
	case config.ProviderTruncate:
		return summarizer.TruncateSummarizer{}, nil
	case config.ProviderYandex:
		httpClient, err := reliability.NewHTTPClient(relCfg, nil)
		if err != nil {
			return nil, fmt.Errorf("create reliability http client for yandex summarizer: %w", err)
		}

		inner = summarizeryandex.New(
			httpClient,
			shared.Yandex.BaseURL,
			shared.Yandex.ModelURI,
			entry.Prompt,
			shared.Yandex.Token,
			shared.Yandex.Temperature,
		)
		keyPrefix = shared.Yandex.ModelURI + "|" + entry.Prompt
	case config.ProviderGemini:
		gemini, err := summarizergem.New(
			ctx,
			shared.Gemini.BaseURL,
			shared.Gemini.Model,
			entry.Prompt,
			shared.Gemini.Token,
			shared.Gemini.Temperature,
		)
		if err != nil {
			return nil, fmt.Errorf("create gemini summarizer client: %w", err)
		}

		inner = gemini
		keyPrefix = "gemini:" + shared.Gemini.Model + "|" + entry.Prompt
	default:
		return nil, fmt.Errorf("unsupported summarization provider: %q", entry.Provider)
	}

	cached := appsummarizer.NewCachedSummarizer(inner, cache, keyPrefix)

	fallback := appsummarizer.NewPassthroughFallbackSummarizer(
		cached,
		logger.With(slog.String("component", "summarizer_fallback")),
		nil,
	)

	return fallback, nil
}
