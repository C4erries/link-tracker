package command

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/filter"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/prioritizer"
)

type RawLinkUpdate struct {
	LinkID      int64
	URL         string
	Description string
	Title       string
	Author      string
	CreatedAt   string
	Kind        string
	Source      string
	TgChatIDs   []int64
}

type Classifier interface {
	Classify(text string) prioritizer.Priority
}

type Submitter interface {
	Submit(ctx context.Context, upd ports.ProcessedUpdate)
}

type ProcessRawUpdateHandler struct {
	filter     *filter.Pipeline
	summarizer ports.SourceSummarizer
	classifier Classifier
	submitter  Submitter
	threshold  int
	logger     *slog.Logger
}

func NewProcessRawUpdateHandler(
	f *filter.Pipeline,
	s ports.SourceSummarizer,
	c Classifier,
	submitter Submitter,
	threshold int,
	logger *slog.Logger,
) *ProcessRawUpdateHandler {
	return &ProcessRawUpdateHandler{
		filter:     f,
		summarizer: s,
		classifier: c,
		submitter:  submitter,
		threshold:  threshold,
		logger:     logger,
	}
}

func (h *ProcessRawUpdateHandler) Handle(ctx context.Context, update RawLinkUpdate) error {
	result := h.filter.Apply(update.Title, update.Description, update.Author)
	if !result.Passed {
		h.logger.DebugContext(ctx, "update filtered out",
			slog.String("reason", string(result.Reason)),
			slog.Int64("linkId", update.LinkID),
		)
		return nil
	}

	classifyText := update.Title
	if strings.TrimSpace(classifyText) == "" {
		classifyText = update.Description
	}
	priority := h.classifier.Classify(classifyText)

	description := update.Description
	descRunes := utf8.RuneCountInString(description)
	if descRunes > h.threshold {
		h.logger.DebugContext(ctx, "calling summarizer",
			slog.Int64("linkId", update.LinkID),
			slog.Int("descriptionRunes", descRunes),
			slog.Int("threshold", h.threshold),
		)

		summary, err := h.summarizer.Summarize(ctx, update.Source, description, h.threshold)
		if err != nil {
			return fmt.Errorf("summarize: %w", err)
		}

		h.logger.DebugContext(ctx, "summarizer responded",
			slog.Int64("linkId", update.LinkID),
			slog.Int("summaryRunes", utf8.RuneCountInString(summary)),
		)
		description = summary
	}

	h.submitter.Submit(ctx, ports.ProcessedUpdate{
		LinkID:      update.LinkID,
		Description: description,
		Title:       update.Title,
		TgChatIDs:   update.TgChatIDs,
		Priority:    priority,
		Author:      update.Author,
		CreatedAt:   update.CreatedAt,
		LinkURL:     update.URL,
		Kind:        update.Kind,
		Source:      update.Source,
	})

	return nil
}
