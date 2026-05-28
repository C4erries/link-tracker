package command_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/filter"
)

const testSummarizeThreshold = 20

func newPassPipeline() *filter.Pipeline {
	return filter.NewPipeline(filter.Rules{})
}

func noopLogger() *slog.Logger { return slog.Default() }

// TC-3.1
func TestProcessRawUpdate_LongText_SummarizerCalled(t *testing.T) {
	t.Parallel()

	longText := strings.Repeat("a", testSummarizeThreshold+1)
	const summary = "short summary"
	const source = "github_repo"

	summarizer := portsmocks.NewSourceSummarizer(t)
	publisher := portsmocks.NewProcessedUpdatePublisher(t)

	summarizer.EXPECT().Summarize(context.Background(), source, longText, testSummarizeThreshold).Return(summary, nil)
	publisher.EXPECT().Publish(context.Background(), ports.ProcessedUpdate{
		LinkID:      1,
		Description: summary,
		TgChatIDs:   []int64{42},
		Priority:    ports.PriorityNormal,
		Source:      source,
	}).Return(nil)

	h := command.NewProcessRawUpdateHandler(newPassPipeline(), summarizer, publisher, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      1,
		Description: longText,
		Source:      source,
		TgChatIDs:   []int64{42},
	})

	require.NoError(t, err)
}

// TC-3.2
func TestProcessRawUpdate_ShortText_SummarizerNotCalled(t *testing.T) {
	t.Parallel()

	shortText := "short"
	publisher := portsmocks.NewProcessedUpdatePublisher(t)
	summarizer := portsmocks.NewSourceSummarizer(t)

	publisher.EXPECT().Publish(context.Background(), ports.ProcessedUpdate{
		LinkID:      2,
		Description: shortText,
		TgChatIDs:   []int64{7},
		Priority:    ports.PriorityNormal,
	}).Return(nil)

	h := command.NewProcessRawUpdateHandler(newPassPipeline(), summarizer, publisher, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      2,
		Description: shortText,
		TgChatIDs:   []int64{7},
	})

	require.NoError(t, err)
}

// TC-3.3
func TestProcessRawUpdate_Filtered_PublisherNotCalled(t *testing.T) {
	t.Parallel()

	pipeline := filter.NewPipeline(filter.Rules{ExcludedAuthors: []string{"bot"}})
	summarizer := portsmocks.NewSourceSummarizer(t)
	publisher := portsmocks.NewProcessedUpdatePublisher(t)

	h := command.NewProcessRawUpdateHandler(pipeline, summarizer, publisher, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      3,
		Description: "some valid long enough text here",
		Author:      "bot",
		TgChatIDs:   []int64{1},
	})

	require.NoError(t, err)
}

// TC-3.4
func TestProcessRawUpdate_PublishError_Propagates(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("kafka unavailable")
	publisher := portsmocks.NewProcessedUpdatePublisher(t)
	summarizer := portsmocks.NewSourceSummarizer(t)

	publisher.EXPECT().Publish(context.Background(), ports.ProcessedUpdate{
		LinkID:      4,
		Description: "hi",
		TgChatIDs:   nil,
		Priority:    ports.PriorityNormal,
	}).Return(wantErr)

	h := command.NewProcessRawUpdateHandler(newPassPipeline(), summarizer, publisher, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      4,
		Description: "hi",
	})

	require.ErrorIs(t, err, wantErr)
}
