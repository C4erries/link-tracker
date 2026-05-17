package summarizer_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/summarizer"
)

const testThreshold = 200

// --- fakes ---

type fakeCache struct {
	store   map[string]string
	getErr  error
	putErr  error
	putKeys []string
}

func newFakeCache() *fakeCache {
	return &fakeCache{store: make(map[string]string)}
}

func (c *fakeCache) Get(_ context.Context, key string) (string, bool, error) {
	if c.getErr != nil {
		return "", false, c.getErr
	}

	v, ok := c.store[key]
	return v, ok, nil
}

func (c *fakeCache) Put(_ context.Context, key, value string) error {
	c.putKeys = append(c.putKeys, key)
	if c.putErr != nil {
		return c.putErr
	}

	c.store[key] = value
	return nil
}

type fakeSummarizer struct {
	result string
	err    error
	callsN int
}

func (s *fakeSummarizer) Summarize(_ context.Context, _ string, _ int) (string, error) {
	s.callsN++
	return s.result, s.err
}

// --- tests ---

func TestCachedSummarizer_CacheHit(t *testing.T) {
	t.Parallel()

	const text = "some update description"
	cache := newFakeCache()
	inner := &fakeSummarizer{result: "should not be called"}

	subject := summarizer.NewCachedSummarizer(inner, cache, "prefix")
	_, _ = subject.Summarize(context.Background(), text, testThreshold)
	inner.callsN = 0

	got, err := subject.Summarize(context.Background(), text, testThreshold)

	require.NoError(t, err)
	assert.Equal(t, inner.result, got)
	assert.Zero(t, inner.callsN, "inner must not be called on cache hit")
}

func TestCachedSummarizer_CacheMiss_CallsInnerAndPuts(t *testing.T) {
	t.Parallel()

	const summary = "summarized text"
	cache := newFakeCache()
	inner := &fakeSummarizer{result: summary}

	subject := summarizer.NewCachedSummarizer(inner, cache, "prefix")
	got, err := subject.Summarize(context.Background(), "long text", testThreshold)

	require.NoError(t, err)
	assert.Equal(t, summary, got)
	assert.Equal(t, 1, inner.callsN, "inner must be called once on miss")
	assert.Len(t, cache.putKeys, 1, "result must be stored in cache")
}

func TestCachedSummarizer_KeyIsStable(t *testing.T) {
	t.Parallel()

	cache1 := newFakeCache()
	cache2 := newFakeCache()
	inner := &fakeSummarizer{result: "ok"}
	text := "same text"
	prefix := "model|prompt"

	s1 := summarizer.NewCachedSummarizer(inner, cache1, prefix)
	s2 := summarizer.NewCachedSummarizer(inner, cache2, prefix)

	_, _ = s1.Summarize(context.Background(), text, testThreshold)
	_, _ = s2.Summarize(context.Background(), text, testThreshold)

	require.Len(t, cache1.putKeys, 1)
	require.Len(t, cache2.putKeys, 1)
	assert.Equal(t, cache1.putKeys[0], cache2.putKeys[0], "same prefix+text must produce the same cache key")
}

func TestCachedSummarizer_DifferentPrefix_DifferentKey(t *testing.T) {
	t.Parallel()

	cache1 := newFakeCache()
	cache2 := newFakeCache()
	inner := &fakeSummarizer{result: "ok"}
	text := "same text"

	s1 := summarizer.NewCachedSummarizer(inner, cache1, "model-a|prompt")
	s2 := summarizer.NewCachedSummarizer(inner, cache2, "model-b|prompt")

	_, _ = s1.Summarize(context.Background(), text, testThreshold)
	_, _ = s2.Summarize(context.Background(), text, testThreshold)

	require.Len(t, cache1.putKeys, 1)
	require.Len(t, cache2.putKeys, 1)
	assert.NotEqual(t, cache1.putKeys[0], cache2.putKeys[0], "different prefix must produce different cache keys")
}

func TestCachedSummarizer_CacheGetError_FallsThroughToInner(t *testing.T) {
	t.Parallel()

	cache := newFakeCache()
	cache.getErr = errors.New("connection refused")
	inner := &fakeSummarizer{result: "fallback result"}

	subject := summarizer.NewCachedSummarizer(inner, cache, "prefix")
	got, err := subject.Summarize(context.Background(), "text", testThreshold)

	require.NoError(t, err)
	assert.Equal(t, "fallback result", got)
	assert.Equal(t, 1, inner.callsN)
}

func TestCachedSummarizer_PutError_DoesNotFailCall(t *testing.T) {
	t.Parallel()

	cache := newFakeCache()
	cache.putErr = errors.New("write failed")
	inner := &fakeSummarizer{result: "result"}

	subject := summarizer.NewCachedSummarizer(inner, cache, "prefix")
	got, err := subject.Summarize(context.Background(), "text", testThreshold)

	require.NoError(t, err, "Put error must not propagate")
	assert.Equal(t, "result", got)
}

func TestCachedSummarizer_InnerError_Propagates(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("summarizer unavailable")
	cache := newFakeCache()
	inner := &fakeSummarizer{err: wantErr}

	subject := summarizer.NewCachedSummarizer(inner, cache, "prefix")
	_, err := subject.Summarize(context.Background(), "text", testThreshold)

	require.ErrorIs(t, err, wantErr)
	assert.Empty(t, cache.putKeys, "nothing must be cached when inner fails")
}
