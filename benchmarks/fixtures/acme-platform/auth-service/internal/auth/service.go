package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/acme/auth-service/internal/store"
	"github.com/acme/events"
	"github.com/acme/kafkax"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

// TokenIssuer creates session tokens for authenticated users.
type TokenIssuer interface {
	Issue(ctx context.Context, userID string) (string, error)
}

// Service implements registration and login.
type Service struct {
	store    store.UserStore
	producer kafkax.Producer
	tokens   TokenIssuer
	now      func() time.Time
}

func NewService(s store.UserStore, p kafkax.Producer, t TokenIssuer) *Service {
	return &Service{store: s, producer: p, tokens: t, now: time.Now}
}

func hash(pw string) string {
	sum := sha256.Sum256([]byte(pw))
	return hex.EncodeToString(sum[:])
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Register creates a user and publishes events.UserRegistered.
func (s *Service) Register(ctx context.Context, email, password string) (store.User, error) {
	u := store.User{ID: newID(), Email: email, PasswordHash: hash(password)}
	if err := s.store.Create(ctx, u); err != nil {
		return store.User{}, fmt.Errorf("create user: %w", err)
	}
	ev := events.UserRegistered{UserID: u.ID, Email: u.Email, CreatedAt: s.now().Unix()}
	if err := s.producer.Publish(ctx, events.TopicUserRegistered, u.ID, ev); err != nil {
		return store.User{}, fmt.Errorf("publish registered: %w", err)
	}
	return u, nil
}

// Login verifies credentials, issues a token and publishes events.UserLoggedIn.
func (s *Service) Login(ctx context.Context, email, password, ip string) (string, error) {
	u, err := s.store.GetByEmail(ctx, email)
	if err != nil || u.PasswordHash != hash(password) {
		return "", ErrInvalidCredentials
	}
	tok, err := s.tokens.Issue(ctx, u.ID)
	if err != nil {
		return "", fmt.Errorf("issue token: %w", err)
	}
	ev := events.UserLoggedIn{UserID: u.ID, SessionID: tok, IP: ip, At: s.now().Unix()}
	if err := s.producer.Publish(ctx, events.TopicUserLoggedIn, u.ID, ev); err != nil {
		return "", fmt.Errorf("publish login: %w", err)
	}
	return tok, nil
}
