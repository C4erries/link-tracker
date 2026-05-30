package command_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/filter"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/prioritizer"
)

const (
	testSummarizeThreshold = 20
	// criticalText should stay under testSummarizeThreshold runes
	criticalText = "critical fix" // 12 runes
)

func newPassPipeline() *filter.Pipeline {
	return filter.NewPipeline(filter.Rules{})
}

func noopLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// always returns medium
func defaultPrioritizer() *prioritizer.Prioritizer {
	return prioritizer.New(prioritizer.Rules{})
}

// captureSubmitter is a spy that records all Submit calls
type captureSubmitter struct {
	mu   sync.Mutex
	upds []ports.ProcessedUpdate
}

func (s *captureSubmitter) Submit(_ context.Context, upd ports.ProcessedUpdate) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.upds = append(s.upds, upd)
}

func (s *captureSubmitter) all() []ports.ProcessedUpdate {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ports.ProcessedUpdate, len(s.upds))
	copy(out, s.upds)
	return out
}

// TC-3.1
func TestProcessRawUpdate_LongText_SummarizerCalled(t *testing.T) {
	t.Parallel()

	longText := strings.Repeat("a", testSummarizeThreshold+1)
	const summary = "short summary"
	const source = "github_repo"

	summarizer := portsmocks.NewSourceSummarizer(t)
	summarizer.EXPECT().Summarize(context.Background(), source, longText, testSummarizeThreshold).Return(summary, nil)

	sub := &captureSubmitter{}
	h := command.NewProcessRawUpdateHandler(newPassPipeline(), summarizer, defaultPrioritizer(), sub, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      1,
		Description: longText,
		Source:      source,
		TgChatIDs:   []int64{42},
	})

	require.NoError(t, err)
	require.Equal(t, []ports.ProcessedUpdate{{
		LinkID:      1,
		Description: summary,
		TgChatIDs:   []int64{42},
		Priority:    prioritizer.PriorityMedium,
		Source:      source,
	}}, sub.all())
}

// TC-3.2
func TestProcessRawUpdate_ShortText_SummarizerNotCalled(t *testing.T) {
	t.Parallel()

	shortText := "short"
	summarizer := portsmocks.NewSourceSummarizer(t)

	sub := &captureSubmitter{}
	h := command.NewProcessRawUpdateHandler(newPassPipeline(), summarizer, defaultPrioritizer(), sub, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      2,
		Description: shortText,
		TgChatIDs:   []int64{7},
	})

	require.NoError(t, err)
	require.Equal(t, []ports.ProcessedUpdate{{
		LinkID:      2,
		Description: shortText,
		TgChatIDs:   []int64{7},
		Priority:    prioritizer.PriorityMedium,
	}}, sub.all())
}

// TC-3.3
func TestProcessRawUpdate_Filtered_SubmitNotCalled(t *testing.T) {
	t.Parallel()

	pipeline := filter.NewPipeline(filter.Rules{ExcludedAuthors: []string{"bot"}})
	summarizer := portsmocks.NewSourceSummarizer(t)
	sub := &captureSubmitter{}

	h := command.NewProcessRawUpdateHandler(pipeline, summarizer, defaultPrioritizer(), sub, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      3,
		Description: "some valid long enough text here",
		Author:      "bot",
		TgChatIDs:   []int64{1},
	})

	require.NoError(t, err)
	require.Empty(t, sub.all())
}

// TC-3.5: URL from RawLinkUpdate flows through to ProcessedUpdate.LinkURL.
func TestProcessRawUpdate_URL_PropagatedToLinkURL(t *testing.T) {
	t.Parallel()

	summarizer := portsmocks.NewSourceSummarizer(t)
	sub := &captureSubmitter{}
	h := command.NewProcessRawUpdateHandler(newPassPipeline(), summarizer, defaultPrioritizer(), sub, testSummarizeThreshold, noopLogger())

	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      5,
		Description: "short",
		URL:         "https://github.com/user/repo/issues/42",
		TgChatIDs:   []int64{1},
	})

	require.NoError(t, err)
	require.Len(t, sub.all(), 1)
	assert.Equal(t, "https://github.com/user/repo/issues/42", sub.all()[0].LinkURL)
}

// TC-3.6: keyword in Title → HIGH priority, even when Description is neutral.
func TestProcessRawUpdate_Title_DrivesPriority(t *testing.T) {
	t.Parallel()

	p := prioritizer.New(prioritizer.Rules{HighKeywords: []string{"critical"}})
	summarizer := portsmocks.NewSourceSummarizer(t)
	sub := &captureSubmitter{}

	h := command.NewProcessRawUpdateHandler(newPassPipeline(), summarizer, p, sub, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      6,
		Title:       "critical fix",
		Description: "plain body",
		TgChatIDs:   []int64{1},
	})

	require.NoError(t, err)
	require.Len(t, sub.all(), 1)
	assert.Equal(t, prioritizer.PriorityHigh, sub.all()[0].Priority)
}

// TC-3.7: keyword in Description body does NOT override neutral Title.
func TestProcessRawUpdate_NoisyBody_DoesNotEscalate(t *testing.T) {
	t.Parallel()

	p := prioritizer.New(prioritizer.Rules{HighKeywords: []string{"critical"}})
	summarizer := portsmocks.NewSourceSummarizer(t)
	sub := &captureSubmitter{}

	h := command.NewProcessRawUpdateHandler(newPassPipeline(), summarizer, p, sub, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      7,
		Title:       "regular update",
		Description: "maybe critical",
		TgChatIDs:   []int64{1},
	})

	require.NoError(t, err)
	require.Len(t, sub.all(), 1)
	assert.Equal(t, prioritizer.PriorityMedium, sub.all()[0].Priority)
}

// TC-3.4: keyword in description → HIGH priority submitted (fallback when Title is empty).
func TestProcessRawUpdate_HighKeyword_PriorityHigh(t *testing.T) {
	t.Parallel()

	p := prioritizer.New(prioritizer.Rules{HighKeywords: []string{"critical"}})
	summarizer := portsmocks.NewSourceSummarizer(t)
	sub := &captureSubmitter{}

	h := command.NewProcessRawUpdateHandler(newPassPipeline(), summarizer, p, sub, testSummarizeThreshold, noopLogger())
	err := h.Handle(context.Background(), command.RawLinkUpdate{
		LinkID:      4,
		Description: criticalText,
		TgChatIDs:   []int64{9},
	})

	require.NoError(t, err)
	require.Len(t, sub.all(), 1)
	require.Equal(t, prioritizer.PriorityHigh, sub.all()[0].Priority)
}
