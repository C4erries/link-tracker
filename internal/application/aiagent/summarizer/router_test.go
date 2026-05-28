package summarizer_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/summarizer"
)

type stubSummarizer struct {
	prefix string
	err    error
}

func (s stubSummarizer) Summarize(_ context.Context, text string, _ int) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	return s.prefix + ":" + text, nil
}

func TestRouter(t *testing.T) {
	t.Parallel()

	github := stubSummarizer{prefix: "github"}
	so := stubSummarizer{prefix: "stackoverflow"}
	fallback := stubSummarizer{prefix: "default"}

	router := summarizer.NewRouter(
		map[string]ports.Summarizer{
			"github_repo":            github,
			"stackoverflow_question": so,
		},
		fallback,
	)

	t.Run("routes to github_repo summarizer", func(t *testing.T) {
		t.Parallel()
		got, err := router.Summarize(context.Background(), "github_repo", "pr body", 200)
		require.NoError(t, err)
		assert.Equal(t, "github:pr body", got)
	})

	t.Run("routes to stackoverflow summarizer", func(t *testing.T) {
		t.Parallel()
		got, err := router.Summarize(context.Background(), "stackoverflow_question", "answer text", 200)
		require.NoError(t, err)
		assert.Equal(t, "stackoverflow:answer text", got)
	})

	t.Run("unknown source falls back to default", func(t *testing.T) {
		t.Parallel()
		got, err := router.Summarize(context.Background(), "unknown_source", "some text", 200)
		require.NoError(t, err)
		assert.Equal(t, "default:some text", got)
	})

	t.Run("empty source falls back to default", func(t *testing.T) {
		t.Parallel()
		got, err := router.Summarize(context.Background(), "", "some text", 200)
		require.NoError(t, err)
		assert.Equal(t, "default:some text", got)
	})
}

func TestRouter_PropagatesError(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("summarizer error")
	errSummarizer := stubSummarizer{err: sentinel}

	router := summarizer.NewRouter(
		map[string]ports.Summarizer{
			"github_repo": errSummarizer,
		},
		stubSummarizer{prefix: "fallback"},
	)

	_, err := router.Summarize(context.Background(), "github_repo", "text", 200)
	require.Error(t, err)
	assert.ErrorIs(t, err, sentinel)
}
