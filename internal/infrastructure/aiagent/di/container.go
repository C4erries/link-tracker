package di

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/grouping"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/prioritizer"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/config"
	appruntime "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/runtime"
)

type AIAgentContainer struct {
	run     appruntime.RunFunc
	closeFn func() error
}

func NewAIAgentContainer(baseLogger *slog.Logger) (*AIAgentContainer, error) {
	if baseLogger == nil {
		return nil, errors.New("base logger is nil")
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	summaryCache, cacheCloseFn, err := newSummaryCache(cfg.Cache)
	if err != nil {
		return nil, fmt.Errorf("build summary cache: %w", err)
	}

	summarizer, err := newSummarizerRouter(
		context.Background(),
		cfg.Summarization,
		cfg.Reliability,
		summaryCache,
		baseLogger,
	)
	if err != nil {
		_ = cacheCloseFn()
		return nil, fmt.Errorf("build summarizer chain: %w", err)
	}

	filterPipeline := newFilterPipeline(cfg.Filtering)

	p := prioritizer.New(prioritizer.Rules{
		HighKeywords: cfg.Prioritization.HighKeywords,
		LowKeywords:  cfg.Prioritization.LowKeywords,
	})

	publisher, err := newOutgoingKafka(cfg.Kafka.Out)
	if err != nil {
		_ = cacheCloseFn()
		return nil, fmt.Errorf("build kafka publisher: %w", err)
	}

	agg := grouping.New(
		grouping.Config{
			Window:  time.Duration(cfg.Grouping.WindowMs) * time.Millisecond,
			MaxSize: cfg.Grouping.MaxSize,
		},
		publisher,
		baseLogger.With(slog.String("component", "grouping_aggregator")),
	)

	handler := command.NewProcessRawUpdateHandler(
		filterPipeline,
		summarizer,
		p,
		agg,
		cfg.Summarization.Threshold,
		baseLogger.With(slog.String("component", "process_raw_update")),
	)

	consumer, err := newIncomingKafka(
		cfg.Kafka.In,
		baseLogger.With(slog.String("component", "kafka_consumer")),
		handler,
	)
	if err != nil {
		_ = agg.Close()
		_ = publisher.Close()
		_ = cacheCloseFn()
		return nil, fmt.Errorf("build kafka consumer: %w", err)
	}

	// aggregator must close before publisher so bufefred updates are flushed first
	closeFn := appruntime.JoinClosers(consumer.Close, agg.Close, publisher.Close, cacheCloseFn)

	return &AIAgentContainer{
		run:     consumer.Run,
		closeFn: closeFn,
	}, nil
}

func (c *AIAgentContainer) Run(ctx context.Context) error {
	if c == nil {
		return errors.New("ai-agent container is nil")
	}

	if c.run == nil {
		return errors.New("run function is nil")
	}

	return c.run(ctx)
}

func (c *AIAgentContainer) Close() error {
	if c == nil || c.closeFn == nil {
		return nil
	}

	return c.closeFn()
}
