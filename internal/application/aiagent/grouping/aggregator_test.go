package grouping_test

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/grouping"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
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

// waitForTimers blocks until n timers have been registered by the loop goroutine.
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

// waitForCount polls until n messages are published or timeout.
// Only needed when we can't use Close() to synchronize (e.g. timer-based flush without closing).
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

// TC-2.1: 3 updates for one chatID (LOW, HIGH, MEDIUM) → 1 publish, numbered description, priority=HIGH.
func TestAggregator_GroupsWithinWindow(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Minute}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	const chatID = int64(1001)

	agg.Submit(ctx, makeUpdate(1, "alpha", chatID, ports.PriorityLow))
	agg.Submit(ctx, makeUpdate(2, "beta", chatID, ports.PriorityHigh))
	agg.Submit(ctx, makeUpdate(3, "gamma", chatID, ports.PriorityMedium))

	clk.waitForTimers(t, 1)
	clk.fireAll()

	got := waitForCount(t, pub, 1)
	require.Len(t, got, 1)
	assert.Equal(t, "1. alpha\n2. beta\n3. gamma", got[0].Description)
	assert.Equal(t, ports.PriorityHigh, got[0].Priority)
	assert.Equal(t, []int64{chatID}, got[0].TgChatIDs)
	assert.Equal(t, int64(1), got[0].LinkID)
}

// TC-2.2: single update publishes as-is.
func TestAggregator_SingleUpdatePassthrough(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Minute}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	agg.Submit(ctx, makeUpdate(7, "only one", 2001, ports.PriorityMedium))

	clk.waitForTimers(t, 1)
	clk.fireAll()

	got := waitForCount(t, pub, 1)
	require.Len(t, got, 1)
	assert.Equal(t, "only one", got[0].Description)
	assert.Equal(t, ports.PriorityMedium, got[0].Priority)
}

// Different chatIDs must not be mixed.
func TestAggregator_DifferentChatIDsNotMixed(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Minute}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	agg.Submit(ctx, makeUpdate(1, "chat A msg 1", 100, ports.PriorityLow))
	agg.Submit(ctx, makeUpdate(2, "chat B msg 1", 200, ports.PriorityHigh))
	agg.Submit(ctx, makeUpdate(3, "chat A msg 2", 100, ports.PriorityMedium))

	clk.waitForTimers(t, 2) // two distinct chatIDs → two timers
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

// Flush by MaxSize before window expires.
func TestAggregator_FlushOnMaxSize(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Hour, MaxSize: 2}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	const chatID = int64(3001)

	agg.Submit(ctx, makeUpdate(1, "first", chatID, ports.PriorityLow))
	assert.Empty(t, pub.published())

	agg.Submit(ctx, makeUpdate(2, "second", chatID, ports.PriorityHigh))

	got := waitForCount(t, pub, 1)
	require.Len(t, got, 1)
	assert.Equal(t, "1. first\n2. second", got[0].Description)
	assert.Equal(t, ports.PriorityHigh, got[0].Priority)
}

// Close() is synchronous — flushes remainder and returns only when done.
func TestAggregator_CloseFlushesRemainder(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Hour}, pub, noopLogger(), clk.NewTimer)

	ctx := context.Background()
	agg.Submit(ctx, makeUpdate(1, "pending", 4001, ports.PriorityMedium))

	clk.waitForTimers(t, 1)
	require.NoError(t, agg.Close()) // blocks until flush done

	got := pub.published()
	require.Len(t, got, 1)
	assert.Equal(t, "pending", got[0].Description)
}

// TgChatIDs=[A,B] creates buckets for both chats.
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
		Priority:    ports.PriorityHigh,
	})

	clk.waitForTimers(t, 2) // two chatIDs → two timers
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

// Window==0 → immediate passthrough without grouping.
func TestAggregator_WindowZeroPassthrough(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	agg := grouping.New(grouping.Config{Window: 0}, pub, noopLogger())

	ctx := context.Background()
	agg.Submit(ctx, makeUpdate(1, "direct", 999, ports.PriorityLow))
	agg.Submit(ctx, makeUpdate(2, "direct2", 999, ports.PriorityHigh))

	got := pub.published()
	require.Len(t, got, 2)
}

// Stale timer from a MaxSize-flushed bucket must not flush the next bucket for the same chatID.
func TestAggregator_StaleTimerDoesNotFlushNewBucket(t *testing.T) {
	t.Parallel()

	pub := &recordingPublisher{}
	clk := &fakeClock{}
	const chatID = int64(5001)

	// MaxSize=2 so first two updates trigger an immediate flush and stop the timer.
	agg := grouping.NewWithTimer(grouping.Config{Window: time.Hour, MaxSize: 2}, pub, noopLogger(), clk.NewTimer)
	ctx := context.Background()

	agg.Submit(ctx, makeUpdate(1, "first", chatID, ports.PriorityLow))
	agg.Submit(ctx, makeUpdate(2, "second", chatID, ports.PriorityHigh))

	// Wait for size-flush (epoch 1 bucket gone, 1 publish).
	got := waitForCount(t, pub, 1)
	require.Len(t, got, 1)

	// New updates → new bucket with epoch 2.
	agg.Submit(ctx, makeUpdate(3, "third", chatID, ports.PriorityMedium))
	clk.waitForTimers(t, 2) // timer 1 (stopped) + timer 2 (new bucket)

	// Fire the stale (first) timer — epoch mismatch, must be ignored.
	clk.timers[0].fire()

	// Fire the real (second) timer — must flush only "third".
	clk.timers[1].fire()

	got = waitForCount(t, pub, 2)
	require.Len(t, got, 2)
	assert.Equal(t, "third", got[1].Description)
}

// --- helpers ------------------------------------------------------------------

func makeUpdate(linkID int64, desc string, chatID int64, prio ports.Priority) ports.ProcessedUpdate {
	return ports.ProcessedUpdate{
		LinkID:      linkID,
		Description: desc,
		TgChatIDs:   []int64{chatID},
		Priority:    prio,
	}
}

func noopLogger() *slog.Logger { return slog.Default() }
