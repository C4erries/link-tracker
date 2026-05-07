package memory

import (
	"context"
	"errors"
	"strings"
	"sync"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/slicesx"
)

type InMemoryStorage struct {
	mu       sync.RWMutex
	sessions map[domain.ChatID]domain.TrackSession
}

func NewInMemoryStorage() *InMemoryStorage {
	return &InMemoryStorage{
		sessions: make(map[domain.ChatID]domain.TrackSession),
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
	r.storage.mu.RLock()
	defer r.storage.mu.RUnlock()

	session, ok := r.storage.sessions[chatID]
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
	session.PendingTags = slicesx.CloneStrings(session.PendingTags)
	r.storage.sessions[chatID] = session

	return nil
}

func (r *TrackRepository) ensureSessionLocked(chatID domain.ChatID) domain.TrackSession {
	session, ok := r.storage.sessions[chatID]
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
		PendingTags: slicesx.CloneStrings(session.PendingTags),
	}
}
