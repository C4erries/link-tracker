package di

import (
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/filter"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
)

func newFilterPipeline(cfg config.FilteringConfig) *filter.Pipeline {
	rules := filter.Rules{
		MinLength:       cfg.MinLength,
		ExcludedAuthors: cfg.ExcludedAuthors,
		StopWords:       cfg.StopWords,
	}

	return filter.NewPipeline(rules)
}
