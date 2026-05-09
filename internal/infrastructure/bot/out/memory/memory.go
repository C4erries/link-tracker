package memory

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type InMemoryStorage struct {
	mu       sync.Mutex
	sessions *expirable.LRU[domain.ChatID, domain.TrackSession]
}

func NewInMemoryStorage(ttl time.Duration, maxSize int) *InMemoryStorage {
	return &InMemoryStorage{
		sessions: expirable.NewLRU[domain.ChatID, domain.TrackSession](maxSize, nil, ttl),
	}
}

type TrackRepository struct {
	storage *InMemoryStorage
}

var ErrTrackSessionMutatorNil = errors.New("track session mutator is nil")

func NewTrackRepository(storage *InMemoryStorage) *TrackRepository {
	return &TrackRepository{storage: storage}
}

func (r *TrackRepository) Get(_ context.Context, chatID domain.ChatID) (domain.TrackSession, error) {
	r.storage.mu.Lock()
	defer r.storage.mu.Unlock()

	session, ok := r.storage.sessions.Get(chatID)
	if !ok {
		return defaultSession(chatID), nil
	}

	return cloneTrackSession(session), nil
}

func (r *TrackRepository) Update(
	_ context.Context,
	chatID domain.ChatID,
	mutate func(session *domain.TrackSession) error,
) error {
	if mutate == nil {
		return ErrTrackSessionMutatorNil
	}

	r.storage.mu.Lock()
	defer r.storage.mu.Unlock()

	session := r.ensureSessionLocked(chatID)
	if err := mutate(&session); err != nil {
		return err
	}

	session.ChatID = chatID
	session.PendingURL = strings.TrimSpace(session.PendingURL)
	session.PendingTags = clonePendingTags(session.PendingTags)

	if session.State == domain.TrackStateIdle {
		r.storage.sessions.Remove(chatID)
		return nil
	}

	r.storage.sessions.Add(chatID, session)

	return nil
}

func (r *TrackRepository) ensureSessionLocked(chatID domain.ChatID) domain.TrackSession {
	session, ok := r.storage.sessions.Get(chatID)
	if !ok {
		return defaultSession(chatID)
	}

	return cloneTrackSession(session)
}

func defaultSession(chatID domain.ChatID) domain.TrackSession {
	return domain.TrackSession{
		ChatID: chatID,
		State:  domain.TrackStateIdle,
	}
}

func cloneTrackSession(session domain.TrackSession) domain.TrackSession {
	return domain.TrackSession{
		ChatID:      session.ChatID,
		State:       session.State,
		PendingURL:  session.PendingURL,
		PendingTags: clonePendingTags(session.PendingTags),
	}
}

func clonePendingTags(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	return append([]string(nil), values...)
}
