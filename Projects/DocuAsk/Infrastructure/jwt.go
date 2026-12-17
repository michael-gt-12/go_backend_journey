package infrastructure

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	domain "docuask/Domain"
)

// JWTService issues and verifies HS256 access tokens (carrying user_id & workspace_id) and 32-byte refresh tokens.
type JWTService struct {
	secret    []byte
	accessTTL time.Duration
	now       func() time.Time
}

var _ domain.TokenService = (*JWTService)(nil)

type jwtClaims struct {
	WorkspaceID string          `json:"workspace_id"`
	Username    string          `json:"username"`
	Role        domain.UserRole `json:"role"`
	jwt.RegisteredClaims
}

// NewJWTService creates a JWTService with the given HMAC secret and access-token TTL.
func NewJWTService(secret string, accessTTL time.Duration) (*JWTService, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("JWT_SECRET is required")
	}
	if accessTTL <= 0 {
		accessTTL = 15 * time.Minute
	}
	return &JWTService{
		secret:    []byte(secret),
		accessTTL: accessTTL,
		now:       time.Now,
	}, nil
}

func (s *JWTService) GenerateAccessToken(user domain.User) (string, int64, error) {
	now := s.now()
	exp := now.Add(s.accessTTL)
	claims := jwtClaims{
		WorkspaceID: user.WorkspaceID,
		Username:    user.Username,
		Role:        user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(s.secret)
	if err != nil {
		return "", 0, fmt.Errorf("sign access token: %w", err)
	}
	return signed, int64(s.accessTTL.Seconds()), nil
}

func (s *JWTService) ParseAccessToken(tokenStr string) (domain.AccessClaims, error) {
	parsed, err := jwt.ParseWithClaims(
		tokenStr,
		&jwtClaims{},
		func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return s.secret, nil
		},
		jwt.WithTimeFunc(s.now),
	)
	if err != nil {
		return domain.AccessClaims{}, domain.ErrUnauthorized
	}
	claims, ok := parsed.Claims.(*jwtClaims)
	if !ok || !parsed.Valid || claims.Subject == "" || claims.WorkspaceID == "" {
		return domain.AccessClaims{}, domain.ErrUnauthorized
	}

	return domain.AccessClaims{
		UserID:      claims.Subject,
		WorkspaceID: claims.WorkspaceID,
		Username:    claims.Username,
		Role:        claims.Role,
	}, nil
}

// GenerateRefreshToken creates 32 random bytes (base64url) and its SHA-256 hex digest (FR-3).
func (s *JWTService) GenerateRefreshToken() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)
	return raw, s.HashRefreshToken(raw), nil
}

func (s *JWTService) HashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
