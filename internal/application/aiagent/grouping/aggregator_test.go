package grouping_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/grouping"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/prioritizer"
)

// --- fake clock ----------------------------------------------------------------

type fakeTimer struct {
	ch   chan time.Time
	once sync.Once
}

func (t *fakeTimer) C() <-chan time.Time { return t.ch }
func (t *fakeTimer) Stop() bool          { return true }
func (t *fakeTimer) fire() {
	t.once.Do(func() { t.ch <- time.Now() })
}

type fakeClock struct {
	mu     sync.Mutex
	timers []*fakeTimer
}

func (c *fakeClock) NewTimer(_ time.Duration) grouping.Timer {
	ft := &fakeTimer{ch: make(chan time.Time, 1)}
	c.mu.Lock()
	c.timers = append(c.timers, ft)
	c.mu.Unlock()
	return ft
}

func (c *fakeClock) fireAll() {
	c.mu.Lock()
	ts := make([]*fakeTimer, len(c.timers))
	copy(ts, c.timers)
	c.mu.Unlock()
	for _, t := range ts {
		t.fire()
	}
}

func (c *fakeClock) waitForTimers(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		count := len(c.timers)
		c.mu.Unlock()
		if count >= n {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d timers to be registered", n)
}

// --- mock publisher ------------------------------------------------------------

type recordingPublisher struct {
	mu      sync.Mutex
	results []ports.ProcessedUpdate
}

func (p *recordingPublisher) Publish(_ context.Context, upd ports.ProcessedUpdate) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.results = append(p.results, upd)
	return nil
}

func (p *recordingPublisher) published() []ports.ProcessedUpdate {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]ports.ProcessedUpdate, len(p.results))
	copy(out, p.results)
	return out
}

func waitForCount(t *testing.T, p *recordingPublisher, n int) []ports.ProcessedUpdate {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		got := p.published()
		if len(got) >= n {
			return got
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d published messages, got %d", n, len(p.published()))
	return nil
}

// --- tests --------------------------------------------------------------------

// TC-2.1
func TestAggregator_GroupsWithinWindow(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Minute}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	const chatID = int64(1001)

	agg.Submit(ctx, makeUpdate(1, "alpha", chatID, prioritizer.PriorityLow))
	agg.Submit(ctx, makeUpdate(2, "beta", chatID, prioritizer.PriorityHigh))
	agg.Submit(ctx, makeUpdate(3, "gamma", chatID, prioritizer.PriorityMedium))

	clk.waitForTimers(t, 1)
	clk.fireAll()

	got := waitForCount(t, pub, 1)
	require.Len(t, got, 1)
	assert.Equal(t, "1. alpha\n2. beta\n3. gamma", got[0].Description)
	assert.Equal(t, prioritizer.PriorityHigh, got[0].Priority)
	assert.Equal(t, []int64{chatID}, got[0].TgChatIDs)
	assert.Equal(t, int64(1), got[0].LinkID)
}

// TC-2.2
func TestAggregator_SingleUpdatePassthrough(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Minute}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	agg.Submit(ctx, makeUpdate(7, "only one", 2001, prioritizer.PriorityMedium))

	clk.waitForTimers(t, 1)
	clk.fireAll()

	got := waitForCount(t, pub, 1)
	require.Len(t, got, 1)
	assert.Equal(t, "only one", got[0].Description)
	assert.Equal(t, prioritizer.PriorityMedium, got[0].Priority)
}

func TestAggregator_DifferentChatIDsNotMixed(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Minute}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	agg.Submit(ctx, makeUpdate(1, "chat A msg 1", 100, prioritizer.PriorityLow))
	agg.Submit(ctx, makeUpdate(2, "chat B msg 1", 200, prioritizer.PriorityHigh))
	agg.Submit(ctx, makeUpdate(3, "chat A msg 2", 100, prioritizer.PriorityMedium))

	clk.waitForTimers(t, 2)
	clk.fireAll()

	got := waitForCount(t, pub, 2)
	require.Len(t, got, 2)

	byChat := map[int64]ports.ProcessedUpdate{}
	for _, g := range got {
		byChat[g.TgChatIDs[0]] = g
	}
	assert.Contains(t, byChat[100].Description, "chat A msg 1")
	assert.Contains(t, byChat[100].Description, "chat A msg 2")
	assert.Equal(t, "chat B msg 1", byChat[200].Description)
}

func TestAggregator_FlushOnMaxSize(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Hour, MaxSize: 2}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	const chatID = int64(3001)

	agg.Submit(ctx, makeUpdate(1, "first", chatID, prioritizer.PriorityLow))
	assert.Empty(t, pub.published())

	agg.Submit(ctx, makeUpdate(2, "second", chatID, prioritizer.PriorityHigh))

	got := waitForCount(t, pub, 1)
	require.Len(t, got, 1)
	assert.Equal(t, "1. first\n2. second", got[0].Description)
	assert.Equal(t, prioritizer.PriorityHigh, got[0].Priority)
}

func TestAggregator_CloseFlushesRemainder(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Hour}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	agg.Submit(ctx, makeUpdate(1, "pending", 4001, prioritizer.PriorityMedium))

	clk.waitForTimers(t, 1)
	require.NoError(t, agg.Close()) // blocks until flush done

	got := pub.published()
	require.Len(t, got, 1)
	assert.Equal(t, "pending", got[0].Description)
}

func TestAggregator_MultiChatIDSplitsToBuckets(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Minute}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	agg.Submit(ctx, ports.ProcessedUpdate{
		LinkID:      10,
		Description: "broadcast",
		TgChatIDs:   []int64{111, 222},
		Priority:    prioritizer.PriorityHigh,
	})

	clk.waitForTimers(t, 2)
	clk.fireAll()

	got := waitForCount(t, pub, 2)
	require.Len(t, got, 2)

	chats := map[int64]bool{}
	for _, g := range got {
		require.Len(t, g.TgChatIDs, 1)
		chats[g.TgChatIDs[0]] = true
		assert.Equal(t, "broadcast", g.Description)
	}
	assert.True(t, chats[111])
	assert.True(t, chats[222])
}

func TestAggregator_WindowZeroPassthrough(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	agg := grouping.New(grouping.Config{Window: 0}, pub, noopLogger())

	ctx := context.Background()
	agg.Submit(ctx, makeUpdate(1, "direct", 999, prioritizer.PriorityLow))
	agg.Submit(ctx, makeUpdate(2, "direct2", 999, prioritizer.PriorityHigh))

	got := pub.published()
	require.Len(t, got, 2)
}

func TestAggregator_StaleTimerDoesNotFlushNewBucket(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	const chatID = int64(5001)

	agg := grouping.NewWithTimer(grouping.Config{Window: time.Hour, MaxSize: 2}, pub, noopLogger(), clk.NewTimer)
	ctx := context.Background()

	agg.Submit(ctx, makeUpdate(1, "first", chatID, prioritizer.PriorityLow))
	agg.Submit(ctx, makeUpdate(2, "second", chatID, prioritizer.PriorityHigh))

	got := waitForCount(t, pub, 1)
	require.Len(t, got, 1)

	agg.Submit(ctx, makeUpdate(3, "third", chatID, prioritizer.PriorityMedium))
	clk.waitForTimers(t, 2)

	clk.timers[0].fire()

	clk.timers[1].fire()

	got = waitForCount(t, pub, 2)
	require.Len(t, got, 2)
	assert.Equal(t, "third", got[1].Description)
}

func TestAggregator_PreservesMetadataFields(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Minute}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	agg.Submit(ctx, ports.ProcessedUpdate{
		LinkID:      42,
		Description: "summary text",
		TgChatIDs:   []int64{1001},
		Priority:    prioritizer.PriorityMedium,
		Author:      "octocat",
		CreatedAt:   "2025-05-28",
		Kind:        "pull_request",
		Source:      "github_repo",
	})

	clk.waitForTimers(t, 1)
	clk.fireAll()

	got := waitForCount(t, pub, 1)
	require.Len(t, got, 1)
	assert.Equal(t, "octocat", got[0].Author)
	assert.Equal(t, "2025-05-28", got[0].CreatedAt)
	assert.Equal(t, "pull_request", got[0].Kind)
	assert.Equal(t, "github_repo", got[0].Source)
}

func TestAggregator_PreservesMetadataOnMultiChatBroadcast(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Minute}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	agg.Submit(ctx, ports.ProcessedUpdate{
		LinkID:      99,
		Description: "broadcast content",
		TgChatIDs:   []int64{111, 222},
		Priority:    prioritizer.PriorityHigh,
		Author:      "alice",
		CreatedAt:   "2025-01-01",
		Kind:        "issue",
		Source:      "github_repo",
	})

	clk.waitForTimers(t, 2)
	clk.fireAll()

	got := waitForCount(t, pub, 2)
	require.Len(t, got, 2)
	for _, g := range got {
		assert.Equal(t, "alice", g.Author)
		assert.Equal(t, "2025-01-01", g.CreatedAt)
		assert.Equal(t, "issue", g.Kind)
		assert.Equal(t, "github_repo", g.Source)
	}
}

// --- helpers ------------------------------------------------------------------

func makeUpdate(linkID int64, desc string, chatID int64, prio prioritizer.Priority) ports.ProcessedUpdate {
	return ports.ProcessedUpdate{
		LinkID:      linkID,
		Description: desc,
		TgChatIDs:   []int64{chatID},
		Priority:    prio,
	}
}

func noopLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
