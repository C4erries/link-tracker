package memory_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/memory"
)

const (
	defaultTestTTL     = time.Hour
	defaultTestMaxSize = 1024
)

func newRepo(t *testing.T, ttl time.Duration, maxSize int) *memory.TrackRepository {
	t.Helper()

	return memory.NewTrackRepository(memory.NewInMemoryStorage(ttl, maxSize))
}

func TestInMemoryStorage_Update_RemovesOnIdle(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newRepo(t, defaultTestTTL, defaultTestMaxSize)
	chatID := domain.ChatID(1)

	require.NoError(t, repo.Update(ctx, chatID, func(s *domain.TrackSession) error {
		s.State = domain.TrackStateAwaitingTags
		s.PendingURL = "https://example.com"
		s.PendingTags = []string{"a"}
		return nil
	}))

	require.NoError(t, repo.Update(ctx, chatID, func(s *domain.TrackSession) error {
		s.State = domain.TrackStateIdle
		s.PendingURL = ""
		s.PendingTags = nil
		return nil
	}))

	got, err := repo.Get(ctx, chatID)
	require.NoError(t, err)
	assert.Equal(t, domain.TrackSession{ChatID: chatID, State: domain.TrackStateIdle}, got)
}

func TestInMemoryStorage_Update_PersistsAwaitingState(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newRepo(t, defaultTestTTL, defaultTestMaxSize)
	chatID := domain.ChatID(7)

	require.NoError(t, repo.Update(ctx, chatID, func(s *domain.TrackSession) error {
		s.State = domain.TrackStateAwaitingTags
		s.PendingURL = "  https://example.com  "
		s.PendingTags = []string{"go", "tracker"}
		return nil
	}))

	got, err := repo.Get(ctx, chatID)
	require.NoError(t, err)
	assert.Equal(t, domain.TrackSession{
		ChatID:      chatID,
		State:       domain.TrackStateAwaitingTags,
		PendingURL:  "https://example.com",
		PendingTags: []string{"go", "tracker"},
	}, got)
}

func TestInMemoryStorage_LRU_EvictsOldest(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newRepo(t, defaultTestTTL, 2)

	for _, id := range []domain.ChatID{1, 2, 3} {
		require.NoError(t, repo.Update(ctx, id, func(s *domain.TrackSession) error {
			s.State = domain.TrackStateAwaitingURL
			return nil
		}))
	}

	gotEvicted, err := repo.Get(ctx, domain.ChatID(1))
	require.NoError(t, err)
	assert.Equal(t, domain.TrackStateIdle, gotEvicted.State, "oldest entry must be evicted")

	for _, id := range []domain.ChatID{2, 3} {
		got, getErr := repo.Get(ctx, id)
		require.NoError(t, getErr)
		assert.Equal(t, domain.TrackStateAwaitingURL, got.State)
	}
}

func TestInMemoryStorage_TTL_ExpiresEntry(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newRepo(t, 20*time.Millisecond, defaultTestMaxSize)
	chatID := domain.ChatID(42)

	require.NoError(t, repo.Update(ctx, chatID, func(s *domain.TrackSession) error {
		s.State = domain.TrackStateAwaitingTags
		return nil
	}))

	time.Sleep(80 * time.Millisecond)

	got, err := repo.Get(ctx, chatID)
	require.NoError(t, err)
	assert.Equal(t, domain.TrackStateIdle, got.State, "entry must expire by TTL")
}

func TestInMemoryStorage_Update_Concurrent(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newRepo(t, defaultTestTTL, defaultTestMaxSize)
	chatID := domain.ChatID(99)

	const goroutines = 50

	var wg sync.WaitGroup
	wg.Add(goroutines)

	for range goroutines {
		go func() {
			defer wg.Done()
			_ = repo.Update(ctx, chatID, func(s *domain.TrackSession) error {
				s.State = domain.TrackStateAwaitingTags
				s.PendingTags = append(s.PendingTags, "x")
				return nil
			})
		}()
	}

	wg.Wait()

	got, err := repo.Get(ctx, chatID)
	require.NoError(t, err)
	assert.Equal(t, domain.TrackStateAwaitingTags, got.State)
	assert.Len(t, got.PendingTags, goroutines, "no updates lost under concurrency")
}
