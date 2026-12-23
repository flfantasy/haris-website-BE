package user

import (
	"context"
	"sync"
)

// MemoryStore keeps users in process memory. Data is lost on restart.
type MemoryStore struct {
	mu        sync.RWMutex
	byID      map[string]User
	idByEmail map[string]string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{byID: map[string]User{}, idByEmail: map[string]string{}}
}

func (s *MemoryStore) Create(_ context.Context, u User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.idByEmail[u.Email]; ok {
		return ErrEmailTaken
	}
	s.byID[u.ID] = u
	s.idByEmail[u.Email] = u.ID
	return nil
}

func (s *MemoryStore) ByID(_ context.Context, id string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.byID[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (s *MemoryStore) ByEmail(_ context.Context, email string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.idByEmail[email]
	if !ok {
		return User{}, ErrNotFound
	}
	return s.byID[id], nil
}
