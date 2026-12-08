package Usecases

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"task_manager/Domain"
	"task_manager/Repositories"
)

// PasswordService hashes and verifies passwords (implemented in Infrastructure).
type PasswordService interface {
	Hash(password string) (string, error)
	Compare(hash, password string) bool
}

// TokenService issues short-lived access JWTs (implemented in Infrastructure).
type TokenService interface {
	Generate(user Domain.User) (string, error)
	TTL() time.Duration // access token lifetime, reported as expires_in
}

// UserUsecase defines the business operations on users.
type UserUsecase interface {
	Register(ctx context.Context, username, password string) (Domain.User, error)
	Login(ctx context.Context, username, password string) (Domain.TokenPair, error)
	Refresh(ctx context.Context, refreshToken string) (Domain.TokenPair, error)
	Logout(ctx context.Context, refreshToken string) error
	Promote(ctx context.Context, id string) error
}

type userUsecase struct {
	repo       Repositories.UserRepository
	passwords  PasswordService
	tokens     TokenService
	refresh    Repositories.RefreshTokenRepository
	refreshTTL time.Duration
}

// NewUserUsecase wires the usecase with its dependencies (all interfaces).
func NewUserUsecase(
	repo Repositories.UserRepository,
	p PasswordService,
	t TokenService,
	refresh Repositories.RefreshTokenRepository,
	refreshTTL time.Duration,
) UserUsecase {
	return &userUsecase{repo: repo, passwords: p, tokens: t, refresh: refresh, refreshTTL: refreshTTL}
}

// Register validates input, rejects duplicates, hashes the password and stores the user.
// The first registered user becomes admin; everyone else is a normal user.
func (u *userUsecase) Register(ctx context.Context, username, password string) (Domain.User, error) {
	username = strings.TrimSpace(username)
	if len(username) < 3 {
		return Domain.User{}, fmt.Errorf("%w: username must be at least 3 characters", Domain.ErrInvalidInput)
	}
	if len(password) < 6 {
		return Domain.User{}, fmt.Errorf("%w: password must be at least 6 characters", Domain.ErrInvalidInput)
	}

	_, err := u.repo.GetByUsername(ctx, username)
	if err == nil {
		return Domain.User{}, Domain.ErrUsernameTaken
	}
	if !errors.Is(err, Domain.ErrNotFound) {
		return Domain.User{}, err
	}

	hash, err := u.passwords.Hash(password)
	if err != nil {
		return Domain.User{}, err
	}

	count, err := u.repo.Count(ctx)
	if err != nil {
		return Domain.User{}, err
	}
	role := Domain.RoleUser
	if count == 0 {
		role = Domain.RoleAdmin
	}

	created, err := u.repo.Create(ctx, Domain.User{Username: username, Password: hash, Role: role})
	if err != nil {
		return Domain.User{}, err
	}
	created.Password = "" // never return the hash
	return created, nil
}

// Login verifies credentials and returns an access + refresh token pair. The
// error is the same for a wrong password and an unknown user, so attackers
// cannot probe usernames.
func (u *userUsecase) Login(ctx context.Context, username, password string) (Domain.TokenPair, error) {
	user, err := u.repo.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		if errors.Is(err, Domain.ErrNotFound) {
			return Domain.TokenPair{}, Domain.ErrInvalidCredentials
		}
		return Domain.TokenPair{}, err
	}
	if !u.passwords.Compare(user.Password, password) {
		return Domain.TokenPair{}, Domain.ErrInvalidCredentials
	}
	return u.issuePair(ctx, user)
}

// Refresh rotates a refresh token: the old one is consumed (deleted) and a
// brand-new pair is issued. Reusing an old token therefore fails.
func (u *userUsecase) Refresh(ctx context.Context, refreshToken string) (Domain.TokenPair, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return Domain.TokenPair{}, Domain.ErrInvalidToken
	}
	userID, err := u.refresh.Consume(ctx, refreshToken)
	if err != nil {
		if errors.Is(err, Domain.ErrNotFound) {
			return Domain.TokenPair{}, Domain.ErrInvalidToken
		}
		return Domain.TokenPair{}, err
	}
	// Load the user again so a role change (e.g. promotion) shows up in the new JWT.
	user, err := u.repo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, Domain.ErrNotFound) {
			return Domain.TokenPair{}, Domain.ErrInvalidToken // user was deleted
		}
		return Domain.TokenPair{}, err
	}
	return u.issuePair(ctx, user)
}

// Logout deletes the refresh token. Logging out twice is fine (idempotent).
// The access token stays valid until it expires, which is why it is short-lived.
func (u *userUsecase) Logout(ctx context.Context, refreshToken string) error {
	if strings.TrimSpace(refreshToken) == "" {
		return nil
	}
	return u.refresh.Delete(ctx, refreshToken)
}

// issuePair signs an access token and stores a new random refresh token.
func (u *userUsecase) issuePair(ctx context.Context, user Domain.User) (Domain.TokenPair, error) {
	access, err := u.tokens.Generate(user)
	if err != nil {
		return Domain.TokenPair{}, err
	}
	refresh, err := newRefreshToken()
	if err != nil {
		return Domain.TokenPair{}, err
	}
	if err := u.refresh.Save(ctx, refresh, user.ID, u.refreshTTL); err != nil {
		return Domain.TokenPair{}, err
	}
	return Domain.TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int64(u.tokens.TTL().Seconds()),
	}, nil
}

// newRefreshToken returns 32 random bytes, base64url encoded (43 characters).
// The token is opaque: it means nothing by itself, only Redis knows its user.
func newRefreshToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Promote makes a user an admin.
func (u *userUsecase) Promote(ctx context.Context, id string) error {
	if _, err := u.repo.GetByID(ctx, id); err != nil {
		return err
	}
	return u.repo.UpdateRole(ctx, id, Domain.RoleAdmin)
}
