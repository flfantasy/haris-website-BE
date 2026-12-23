// Package session stores login sessions.
package session

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("session not found or expired")

type Session struct {
	UserID    string
	ExpiresAt time.Time
}

// Store persists sessions by the hash of their token, so a leaked store does
// not expose usable tokens.
type Store interface {
	Save(ctx context.Context, tokenHash string, s Session) error
	// Get returns ErrNotFound if the session does not exist or has expired.
	Get(ctx context.Context, tokenHash string) (Session, error)
	Delete(ctx context.Context, tokenHash string) error
}
