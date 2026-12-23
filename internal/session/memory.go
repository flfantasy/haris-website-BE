package session

import (
	"context"
	"sync"
	"time"
)

const purgeInterval = 10 * time.Minute

// MemoryStore keeps sessions in process memory. Data is lost on restart.
type MemoryStore struct {
	mu        sync.Mutex
	sessions  map[string]Session
	nextPurge time.Time
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{sessions: map[string]Session{}}
}

func (m *MemoryStore) Save(_ context.Context, tokenHash string, s Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if now := time.Now(); now.After(m.nextPurge) {
		for k, v := range m.sessions {
			if !now.Before(v.ExpiresAt) {
				delete(m.sessions, k)
			}
		}
		m.nextPurge = now.Add(purgeInterval)
	}
	m.sessions[tokenHash] = s
	return nil
}

func (m *MemoryStore) Get(_ context.Context, tokenHash string) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[tokenHash]
	if !ok {
		return Session{}, ErrNotFound
	}
	if !time.Now().Before(s.ExpiresAt) {
		delete(m.sessions, tokenHash)
		return Session{}, ErrNotFound
	}
	return s, nil
}

func (m *MemoryStore) Delete(_ context.Context, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, tokenHash)
	return nil
}
