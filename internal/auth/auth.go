// Package auth implements registration, login and session handling.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/flfantasy/haris-website-BE/internal/session"
	"github.com/flfantasy/haris-website-BE/internal/user"
)

const (
	MinPasswordChars = 8
	// MaxPasswordBytes is the bcrypt input limit.
	MaxPasswordBytes = 72
	maxEmailBytes    = 254
)

var (
	ErrInvalidEmail       = errors.New("invalid email")
	ErrInvalidPassword    = errors.New("invalid password length")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthenticated    = errors.New("unauthenticated")
)

type Service struct {
	users      user.Store
	sessions   session.Store
	sessionTTL time.Duration
	// dummyHash is compared when the email is unknown, so that response time
	// does not reveal whether an account exists.
	dummyHash []byte
}

func NewService(users user.Store, sessions session.Store, sessionTTL time.Duration) (*Service, error) {
	dummy, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("generate dummy hash: %w", err)
	}
	return &Service{users: users, sessions: sessions, sessionTTL: sessionTTL, dummyHash: dummy}, nil
}

// Token is a newly issued session token. Value is only ever known to the client.
type Token struct {
	Value     string
	ExpiresAt time.Time
}

// Register creates a user and logs them in.
func (s *Service) Register(ctx context.Context, email, password string) (user.User, Token, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return user.User{}, Token{}, err
	}
	if utf8.RuneCountInString(password) < MinPasswordChars || len(password) > MaxPasswordBytes {
		return user.User{}, Token{}, ErrInvalidPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return user.User{}, Token{}, fmt.Errorf("hash password: %w", err)
	}
	u := user.User{ID: rand.Text(), Email: email, PasswordHash: hash, CreatedAt: time.Now().UTC()}
	if err := s.users.Create(ctx, u); err != nil {
		return user.User{}, Token{}, err
	}
	t, err := s.issue(ctx, u.ID)
	return u, t, err
}

// Login returns ErrInvalidCredentials for both unknown emails and wrong passwords.
func (s *Service) Login(ctx context.Context, email, password string) (user.User, Token, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return user.User{}, Token{}, ErrInvalidCredentials
	}
	u, err := s.users.ByEmail(ctx, email)
	if errors.Is(err, user.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		return user.User{}, Token{}, ErrInvalidCredentials
	}
	if err != nil {
		return user.User{}, Token{}, err
	}
	if bcrypt.CompareHashAndPassword(u.PasswordHash, []byte(password)) != nil {
		return user.User{}, Token{}, ErrInvalidCredentials
	}
	t, err := s.issue(ctx, u.ID)
	return u, t, err
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.sessions.Delete(ctx, hashToken(token))
}

// Authenticate returns the user owning the token, or ErrUnauthenticated.
func (s *Service) Authenticate(ctx context.Context, token string) (user.User, error) {
	sess, err := s.sessions.Get(ctx, hashToken(token))
	if errors.Is(err, session.ErrNotFound) {
		return user.User{}, ErrUnauthenticated
	}
	if err != nil {
		return user.User{}, err
	}
	u, err := s.users.ByID(ctx, sess.UserID)
	if errors.Is(err, user.ErrNotFound) {
		return user.User{}, ErrUnauthenticated
	}
	return u, err
}

func (s *Service) issue(ctx context.Context, userID string) (Token, error) {
	t := Token{Value: rand.Text(), ExpiresAt: time.Now().Add(s.sessionTTL)}
	err := s.sessions.Save(ctx, hashToken(t.Value), session.Session{UserID: userID, ExpiresAt: t.ExpiresAt})
	if err != nil {
		return Token{}, fmt.Errorf("save session: %w", err)
	}
	return t, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	// ParseAddress also accepts "Name <a@b.c>"; require a bare address.
	if err != nil || addr.Address != email || len(email) > maxEmailBytes {
		return "", ErrInvalidEmail
	}
	return email, nil
}
