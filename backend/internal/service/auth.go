package service

import (
	"context"
	"errors"

	"github.com/s7-project/mockinterview-initial/backend/internal/auth"
	"github.com/s7-project/mockinterview-initial/backend/internal/domain"
	"github.com/s7-project/mockinterview-initial/backend/internal/repository"
)

// AuthService owns registration and login.
type AuthService struct {
	users  *repository.Users
	tokens *auth.Tokens
}

func NewAuthService(users *repository.Users, tokens *auth.Tokens) *AuthService {
	return &AuthService{users: users, tokens: tokens}
}

// Register creates an account and returns the user plus a fresh access token.
// The email must already be normalised (lowercase, trimmed).
func (s *AuthService) Register(ctx context.Context, fullName, email, password string) (domain.User, string, error) {
	if existing, err := s.users.ByEmail(ctx, email); err == nil && existing != nil {
		return domain.User{}, "", newErr(KindConflict, "An account with this email already exists")
	} else if err != nil && !errorsIsNotFound(err) {
		return domain.User{}, "", err
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return domain.User{}, "", err
	}
	user, err := s.users.Create(ctx, domain.User{
		FullName:     fullName,
		Email:        email,
		PasswordHash: hash,
	})
	if err != nil {
		// Lost a race against a concurrent registration on the same email.
		return domain.User{}, "", newErr(KindConflict, "An account with this email already exists")
	}
	token, err := s.tokens.New(user.ID)
	if err != nil {
		return domain.User{}, "", err
	}
	return user, token, nil
}

// Login verifies credentials and returns the user plus an access token.
func (s *AuthService) Login(ctx context.Context, email, password string) (domain.User, string, error) {
	user, err := s.users.ByEmail(ctx, email)
	if err != nil {
		if errorsIsNotFound(err) {
			return domain.User{}, "", newErr(KindUnauthorized, "Incorrect email or password")
		}
		return domain.User{}, "", err
	}
	if !auth.VerifyPassword(password, user.PasswordHash) {
		return domain.User{}, "", newErr(KindUnauthorized, "Incorrect email or password")
	}
	token, err := s.tokens.New(user.ID)
	if err != nil {
		return domain.User{}, "", err
	}
	return *user, token, nil
}

// User fetches the account behind a token (used by the auth middleware).
func (s *AuthService) User(ctx context.Context, id int64) (*domain.User, error) {
	return s.users.ByID(ctx, id)
}

func errorsIsNotFound(err error) bool {
	return errors.Is(err, repository.ErrNotFound)
}
