// Package user defines the user model and its storage.
package user

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound   = errors.New("user not found")
	ErrEmailTaken = errors.New("email already registered")
)

type User struct {
	ID           string
	Email        string
	PasswordHash []byte
	CreatedAt    time.Time
}

// Store persists users. Emails are expected to be normalized by the caller.
type Store interface {
	// Create returns ErrEmailTaken if the email is already registered.
	Create(ctx context.Context, u User) error
	// ByID and ByEmail return ErrNotFound if there is no such user.
	ByID(ctx context.Context, id string) (User, error)
	ByEmail(ctx context.Context, email string) (User, error)
}
