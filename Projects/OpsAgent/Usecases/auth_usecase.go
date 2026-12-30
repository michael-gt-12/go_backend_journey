package usecases

import (
	"context"
	"fmt"
	"strings"

	domain "opsagent/Domain"
)

type authUsecase struct {
	users  domain.UserRepository
	hasher domain.PasswordHasher
	jwt    domain.JWTService
}

// NewAuthUsecase constructs a domain.AuthUsecase.
func NewAuthUsecase(users domain.UserRepository, hasher domain.PasswordHasher, jwt domain.JWTService) domain.AuthUsecase {
	return &authUsecase{
		users:  users,
		hasher: hasher,
		jwt:    jwt,
	}
}

func (u *authUsecase) Register(ctx context.Context, username, password string) (domain.User, error) {
	trimmed := strings.TrimSpace(username)
	if len(trimmed) < 3 || len(password) < 6 {
		return domain.User{}, fmt.Errorf("%w: username (>=3 chars) and password (>=6 chars) are required", domain.ErrInvalidInput)
	}
	hash, err := u.hasher.Hash(password)
	if err != nil {
		return domain.User{}, fmt.Errorf("hash password: %w", err)
	}
	return u.users.CreateUser(ctx, trimmed, hash)
}

func (u *authUsecase) Login(ctx context.Context, username, password string) (string, domain.User, error) {
	trimmed := strings.TrimSpace(username)
	if trimmed == "" || password == "" {
		return "", domain.User{}, domain.ErrUnauthorized
	}
	user, err := u.users.GetByUsername(ctx, trimmed)
	if err != nil {
		return "", domain.User{}, domain.ErrUnauthorized
	}
	if err := u.hasher.Compare(user.PasswordHash, password); err != nil {
		return "", domain.User{}, domain.ErrUnauthorized
	}
	token, err := u.jwt.GenerateToken(user)
	if err != nil {
		return "", domain.User{}, fmt.Errorf("issue token: %w", err)
	}
	return token, user, nil
}
