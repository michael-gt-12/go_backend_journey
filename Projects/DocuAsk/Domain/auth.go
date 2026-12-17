package domain

import (
	"context"
	"errors"
	"time"
)

// UserRole represents the workspace role of a DocuAsk user.
type UserRole string

const (
	RoleOwner  UserRole = "owner"
	RoleMember UserRole = "member"
)

var (
	ErrDuplicateUsername   = errors.New("username already exists")
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrInvalidRefreshToken = errors.New("invalid or expired refresh token")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrInvalidAuthInput    = errors.New("invalid auth input")
)

// User represents a registered DocuAsk user belonging to one workspace.
type User struct {
	ID           string
	WorkspaceID  string
	Username     string
	PasswordHash string
	Role         UserRole
	CreatedAt    time.Time
}

// RefreshToken represents a hashed refresh token persisted in PostgreSQL.
type RefreshToken struct {
	TokenHash string
	UserID    string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// AccessClaims holds the verified identity extracted from a JWT access token (FR-6).
type AccessClaims struct {
	UserID      string
	WorkspaceID string
	Username    string
	Role        UserRole
}

// AuthTokens holds the token pair returned on login and refresh.
type AuthTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

// PasswordHasher abstracts password hashing and verification.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) error
}

// TokenService abstracts JWT access tokens and opaque refresh token generation/hashing.
type TokenService interface {
	GenerateAccessToken(user User) (token string, expiresInSeconds int64, err error)
	ParseAccessToken(token string) (AccessClaims, error)
	GenerateRefreshToken() (raw string, hash string, err error)
	HashRefreshToken(raw string) string
}

// AuthRepository defines persistence operations for workspaces, users, and refresh tokens.
type AuthRepository interface {
	RegisterUserWithWorkspace(ctx context.Context, username, passwordHash string) (User, error)
	GetUserByUsername(ctx context.Context, username string) (User, error)
	SaveRefreshToken(ctx context.Context, token RefreshToken) error
	RotateRefreshToken(ctx context.Context, oldHash string, newToken RefreshToken, now time.Time) (User, error)
	DeleteRefreshToken(ctx context.Context, tokenHash string) error
}
