package outbox_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	scrapperconfig "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/scheduler/outbox"
	outboxmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/scheduler/outbox/mocks"
)

func TestNewRunnerValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		logger  *slog.Logger
		repo    outbox.Repository
		pub     outbox.Publisher
		config  scrapperconfig.OutboxRunnerConfig
		wantErr error
	}{
		{
			name:    "logger is nil",
			repo:    outboxmocks.NewRepository(t),
			pub:     outboxmocks.NewPublisher(t),
			config:  testConfig(),
			wantErr: outbox.ErrLoggerNil,
		},
		{
			name:    "repository is nil",
			logger:  testLogger(),
			pub:     outboxmocks.NewPublisher(t),
			config:  testConfig(),
			wantErr: outbox.ErrOutboxRepositoryNil,
		},
		{
			name:    "publisher is nil",
			logger:  testLogger(),
			repo:    outboxmocks.NewRepository(t),
			config:  testConfig(),
			wantErr: outbox.ErrEventPublisherNil,
		},
		{
			name:   "config is invalid",
			logger: testLogger(),
			repo:   outboxmocks.NewRepository(t),
			pub:    outboxmocks.NewPublisher(t),
			config: func() scrapperconfig.OutboxRunnerConfig {
				cfg := testConfig()
				cfg.PublishBatchSize = 0

				return cfg
			}(),
			wantErr: outbox.ErrOutboxPublishBatchInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			runner, err := outbox.NewRunner(tt.logger, tt.repo, tt.pub, tt.config)

			require.Error(t, err)
			assert.Nil(t, runner)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestProcessBatchPublishesBatchesAndMarksSent(t *testing.T) {
	t.Parallel()

	events := newEvents(5)
	repo := outboxmocks.NewRepository(t)
	pub := outboxmocks.NewPublisher(t)
	published := newCallRecorder()
	sent := newCallRecorder()

	cfg := testConfig()
	cfg.BatchSize = 5
	cfg.PublishBatchSize = 2
	cfg.Workers = 2

	repo.EXPECT().
		ReservePending(mock.Anything, cfg.BatchSize, cfg.ReserveTTL).
		Return(events, nil).
		Once()
	pub.EXPECT().
		PublishBatch(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, batch []*contracts.OutboxEvent) error {
			published.add(batch)

			return nil
		}).
		Times(3)
	repo.EXPECT().
		MarkSent(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, batch []*contracts.OutboxEvent) error {
			sent.add(batch)

			return nil
		}).
		Times(3)

	runner := newRunner(t, repo, pub, cfg)

	err := runner.ProcessBatch(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []int{1, 2, 2}, sortedBatchSizes(published.calls()))
	assert.Equal(t, eventIDs(events), sortedIDs(snapshotsIDs(sent.calls())))
}

func TestProcessBatchRetriesThenMarksSent(t *testing.T) {
	t.Parallel()

	publishErr := errors.New("kafka is unavailable")
	events := newEvents(2)
	repo := outboxmocks.NewRepository(t)
	pub := outboxmocks.NewPublisher(t)
	sent := newCallRecorder()

	cfg := testConfig()
	cfg.MaxAttempts = 3
	cfg.PublishBatchSize = 2
	cfg.Workers = 1

	repo.EXPECT().
		ReservePending(mock.Anything, cfg.BatchSize, cfg.ReserveTTL).
		Return(events, nil).
		Once()
	pub.EXPECT().
		PublishBatch(mock.Anything, sameEvents(events)).
		Return(publishErr).
		Once()
	repo.EXPECT().
		MarkRetry(mock.Anything, matchesSnapshot([]eventSnapshot{
			{id: events[0].ID, attempts: 1},
			{id: events[1].ID, attempts: 1},
		}), publishErr).
		Return(nil).
		Once()
	pub.EXPECT().
		PublishBatch(mock.Anything, sameEvents(events)).
		Return(nil).
		Once()
	repo.EXPECT().
		MarkSent(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, batch []*contracts.OutboxEvent) error {
			sent.add(batch)

			return nil
		}).
		Once()

	runner := newRunner(t, repo, pub, cfg)

	err := runner.ProcessBatch(context.Background())

	require.NoError(t, err)
	assert.Equal(t, eventIDs(events), sortedIDs(snapshotsIDs(sent.calls())))
}

func TestProcessBatchMarksFailedWhenRetriesExhausted(t *testing.T) {
	t.Parallel()

	publishErr := errors.New("kafka is down")
	events := newEvents(1)
	repo := outboxmocks.NewRepository(t)
	pub := outboxmocks.NewPublisher(t)

	cfg := testConfig()
	cfg.MaxAttempts = 2
	cfg.PublishBatchSize = 1
	cfg.Workers = 1

	repo.EXPECT().
		ReservePending(mock.Anything, cfg.BatchSize, cfg.ReserveTTL).
		Return(events, nil).
		Once()
	pub.EXPECT().
		PublishBatch(mock.Anything, sameEvents(events)).
		Return(publishErr).
		Twice()
	repo.EXPECT().
		MarkRetry(mock.Anything, matchesSnapshot([]eventSnapshot{{id: events[0].ID, attempts: 1}}), publishErr).
		Return(nil).
		Once()
	repo.EXPECT().
		MarkFailed(mock.Anything, matchesSnapshot([]eventSnapshot{{id: events[0].ID, attempts: 2}}), publishErr).
		Return(nil).
		Once()

	runner := newRunner(t, repo, pub, cfg)

	err := runner.ProcessBatch(context.Background())

	require.NoError(t, err)
}

func TestProcessBatchProcessesPublishBatchesConcurrently(t *testing.T) {
	t.Parallel()

	events := newEvents(4)
	repo := &concurrentRepository{reserved: events}
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	pub := &blockingPublisher{
		publish: func(ctx context.Context, _ []*contracts.OutboxEvent, _ int) error {
			entered <- struct{}{}

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-release:
				return nil
			}
		},
	}

	cfg := testConfig()
	cfg.BatchSize = 4
	cfg.PublishBatchSize = 2
	cfg.Workers = 2

	runner := newRunner(t, repo, pub, cfg)
	errCh := make(chan error, 1)

	go func() {
		errCh <- runner.ProcessBatch(context.Background())
	}()

	requirePublishStarted(t, entered)
	requirePublishStarted(t, entered)
	close(release)

	require.NoError(t, <-errCh)
	assert.Equal(t, []int{2, 2}, sortedBatchSizes(pub.calls()))
	assert.Equal(t, eventIDs(events), sortedIDs(repo.sentIDs()))
}

func TestProcessBatchErrors(t *testing.T) {
	t.Parallel()

	reserveErr := errors.New("reserve failed")
	markRetryErr := errors.New("mark retry failed")

	tests := []struct {
		name    string
		ctx     context.Context
		setup   func(*outboxmocks.Repository, *outboxmocks.Publisher)
		wantErr error
	}{
		{
			name:    "nil context",
			wantErr: outbox.ErrContextNil,
		},
		{
			name: "reserve failed",
			ctx:  context.Background(),
			setup: func(repo *outboxmocks.Repository, _ *outboxmocks.Publisher) {
				cfg := testConfig()
				repo.EXPECT().
					ReservePending(mock.Anything, cfg.BatchSize, cfg.ReserveTTL).
					Return(nil, reserveErr).
					Once()
			},
			wantErr: reserveErr,
		},
		{
			name: "mark retry failed",
			ctx:  context.Background(),
			setup: func(repo *outboxmocks.Repository, pub *outboxmocks.Publisher) {
				events := newEvents(1)
				publishErr := errors.New("publish failed")
				cfg := testConfig()
				repo.EXPECT().
					ReservePending(mock.Anything, cfg.BatchSize, cfg.ReserveTTL).
					Return(events, nil).
					Once()
				pub.EXPECT().
					PublishBatch(mock.Anything, sameEvents(events)).
					Return(publishErr).
					Once()
				repo.EXPECT().
					MarkRetry(mock.Anything, mock.Anything, publishErr).
					Return(markRetryErr).
					Once()
			},
			wantErr: markRetryErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := outboxmocks.NewRepository(t)
			pub := outboxmocks.NewPublisher(t)

			if tt.setup != nil {
				tt.setup(repo, pub)
			}

			runner := newRunner(t, repo, pub, testConfig())

			err := runner.ProcessBatch(tt.ctx)

			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

type concurrentRepository struct {
	mu sync.Mutex

	reserved   []*contracts.OutboxEvent
	reserveErr error

	reserveLimit uint64
	reserveTTL   time.Duration

	sent         [][]eventSnapshot
	retried      [][]eventSnapshot
	failed       [][]eventSnapshot
	markSentErr  error
	markRetryErr error
	markFailErr  error
}

func (m *concurrentRepository) ReservePending(
	_ context.Context,
	limit uint64,
	reserveTTL time.Duration,
) ([]*contracts.OutboxEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.reserveLimit = limit
	m.reserveTTL = reserveTTL

	if m.reserveErr != nil {
		return nil, m.reserveErr
	}

	return append([]*contracts.OutboxEvent(nil), m.reserved...), nil
}

func (m *concurrentRepository) MarkSent(_ context.Context, events []*contracts.OutboxEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.markSentErr != nil {
		return m.markSentErr
	}

	m.sent = append(m.sent, snapshot(events))

	return nil
}

func (m *concurrentRepository) MarkRetry(_ context.Context, events []*contracts.OutboxEvent, _ error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.markRetryErr != nil {
		return m.markRetryErr
	}

	m.retried = append(m.retried, snapshot(events))

	return nil
}

func (m *concurrentRepository) MarkFailed(_ context.Context, events []*contracts.OutboxEvent, _ error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.markFailErr != nil {
		return m.markFailErr
	}

	m.failed = append(m.failed, snapshot(events))

	return nil
}

func (m *concurrentRepository) sentIDs() []uuid.UUID {
	m.mu.Lock()
	defer m.mu.Unlock()

	return snapshotsIDs(m.sent)
}

type blockingPublisher struct {
	mu      sync.Mutex
	batches [][]eventSnapshot
	publish func(context.Context, []*contracts.OutboxEvent, int) error
}

func (m *blockingPublisher) PublishBatch(ctx context.Context, events []*contracts.OutboxEvent) error {
	m.mu.Lock()
	m.batches = append(m.batches, snapshot(events))
	call := len(m.batches)
	publish := m.publish
	m.mu.Unlock()

	if publish == nil {
		return nil
	}

	return publish(ctx, events, call)
}

func (m *blockingPublisher) calls() [][]eventSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()

	return cloneSnapshotCalls(m.batches)
}

type eventSnapshot struct {
	id       uuid.UUID
	attempts int
}

func sameEvents(want []*contracts.OutboxEvent) interface{} {
	return mock.MatchedBy(func(got []*contracts.OutboxEvent) bool {
		return slices.Equal(eventIDs(got), eventIDs(want))
	})
}

func matchesSnapshot(want []eventSnapshot) interface{} {
	return mock.MatchedBy(func(got []*contracts.OutboxEvent) bool {
		return snapshotsEqual(snapshot(got), want)
	})
}

func snapshotsEqual(left, right []eventSnapshot) bool {
	return slices.EqualFunc(left, right, func(leftEvent, rightEvent eventSnapshot) bool {
		return leftEvent.id == rightEvent.id && leftEvent.attempts == rightEvent.attempts
	})
}

type callRecorder struct {
	mu        sync.Mutex
	snapshots [][]eventSnapshot
}

func newCallRecorder() *callRecorder {
	return &callRecorder{}
}

func (r *callRecorder) add(events []*contracts.OutboxEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.snapshots = append(r.snapshots, snapshot(events))
}

func (r *callRecorder) calls() [][]eventSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()

	return cloneSnapshotCalls(r.snapshots)
}

func newRunner(
	t *testing.T,
	repo outbox.Repository,
	pub outbox.Publisher,
	cfg scrapperconfig.OutboxRunnerConfig,
) *outbox.Runner {
	t.Helper()

	runner, err := outbox.NewRunner(testLogger(), repo, pub, cfg)
	require.NoError(t, err)

	return runner
}

func testConfig() scrapperconfig.OutboxRunnerConfig {
	return scrapperconfig.OutboxRunnerConfig{
		PollInterval:     time.Hour,
		BatchSize:        10,
		PublishBatchSize: 2,
		Workers:          2,
		ReserveTTL:       time.Second,
		MaxAttempts:      3,
		InitialBackoff:   time.Millisecond,
		MaxBackoff:       time.Millisecond,
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newEvents(count int) []*contracts.OutboxEvent {
	events := make([]*contracts.OutboxEvent, 0, count)
	for range count {
		events = append(events, &contracts.OutboxEvent{
			ID:        uuid.New(),
			EventType: contracts.LinkUpdateEventType,
			Payload:   []byte(`{"id":1}`),
		})
	}

	return events
}

func snapshot(events []*contracts.OutboxEvent) []eventSnapshot {
	snapshots := make([]eventSnapshot, 0, len(events))
	for _, event := range events {
		snapshots = append(snapshots, eventSnapshot{
			id:       event.ID,
			attempts: event.Attempts,
		})
	}

	return snapshots
}

func cloneSnapshotCalls(calls [][]eventSnapshot) [][]eventSnapshot {
	clone := make([][]eventSnapshot, 0, len(calls))
	for _, call := range calls {
		clone = append(clone, append([]eventSnapshot(nil), call...))
	}

	return clone
}

func snapshotsIDs(calls [][]eventSnapshot) []uuid.UUID {
	ids := make([]uuid.UUID, 0)

	for _, call := range calls {
		for _, event := range call {
			ids = append(ids, event.id)
		}
	}

	return ids
}

func eventIDs(events []*contracts.OutboxEvent) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(events))

	for _, event := range events {
		ids = append(ids, event.ID)
	}

	return sortedIDs(ids)
}

func sortedIDs(ids []uuid.UUID) []uuid.UUID {
	sorted := append([]uuid.UUID(nil), ids...)
	slices.SortFunc(sorted, func(left, right uuid.UUID) int {
		return strings.Compare(left.String(), right.String())
	})

	return sorted
}

func sortedBatchSizes(calls [][]eventSnapshot) []int {
	sizes := make([]int, 0, len(calls))
	for _, call := range calls {
		sizes = append(sizes, len(call))
	}

	slices.Sort(sizes)

	return sizes
}

func requirePublishStarted(t *testing.T, entered <-chan struct{}) {
	t.Helper()

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("expected publish batch to start")
	}
}
