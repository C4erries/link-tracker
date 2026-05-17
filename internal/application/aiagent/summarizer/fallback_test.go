package summarizer_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/summarizer"
)

func noopLogger() *slog.Logger { return slog.Default() }

func TestPassthroughFallback_InnerSuccess_PropagatesResult(t *testing.T) {
	t.Parallel()

	inner := &fakeSummarizer{result: "summarized"}
	s := summarizer.NewPassthroughFallbackSummarizer(inner, noopLogger(), nil)

	got, err := s.Summarize(context.Background(), "long text", 10)

	require.NoError(t, err)
	assert.Equal(t, "summarized", got)
}

func TestPassthroughFallback_InnerError_ReturnsTruncated(t *testing.T) {
	t.Parallel()

	inner := &fakeSummarizer{err: errors.New("unavailable")}
	fallbackCalled := false
	s := summarizer.NewPassthroughFallbackSummarizer(inner, noopLogger(), func() { fallbackCalled = true })

	// text of 5 runes, threshold=3 -> "abc..."
	got, err := s.Summarize(context.Background(), "abcde", 3)

	require.NoError(t, err)
	assert.Equal(t, "abc...", got)
	assert.True(t, fallbackCalled, "onFallback must be called on error")
}

func TestPassthroughFallback_InnerError_ShortText_NoEllipsis(t *testing.T) {
	t.Parallel()

	inner := &fakeSummarizer{err: errors.New("err")}
	s := summarizer.NewPassthroughFallbackSummarizer(inner, noopLogger(), nil)

	got, err := s.Summarize(context.Background(), "hi", 100)

	require.NoError(t, err)
	assert.Equal(t, "hi", got)
}
