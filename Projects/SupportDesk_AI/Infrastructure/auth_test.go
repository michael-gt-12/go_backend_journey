package infrastructure

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
)

func TestBcryptHasher(t *testing.T) {
	h := NewBcryptHasher()
	hash, err := h.Hash("s3cr3t-pass")
	require.NoError(t, err)
	require.NotEqual(t, "s3cr3t-pass", hash)
	require.NoError(t, h.Compare(hash, "s3cr3t-pass"))
	require.Error(t, h.Compare(hash, "wrong-pass"))
}

func TestJWTService_AccessAndRefreshTokens(t *testing.T) {
	svc, err := NewJWTService("super-secret-jwt-key", 15*time.Minute)
	require.NoError(t, err)

	user := domain.User{
		ID:       "usr_1",
		Username: "admin",
		Role:     domain.RoleAdmin,
	}

	token, expiresIn, err := svc.GenerateAccessToken(user)
	require.NoError(t, err)
	require.Equal(t, int64(900), expiresIn)

	claims, err := svc.ParseAccessToken(token)
	require.NoError(t, err)
	require.Equal(t, "usr_1", claims.UserID)
	require.Equal(t, "admin", claims.Username)
	require.Equal(t, domain.RoleAdmin, claims.Role)

	_, err = svc.ParseAccessToken(token + "tamper")
	require.ErrorIs(t, err, domain.ErrUnauthorized)

	raw, hash, err := svc.GenerateRefreshToken()
	require.NoError(t, err)
	require.NotEmpty(t, raw)
	require.Len(t, hash, 64) // SHA-256 hex
	require.Equal(t, hash, svc.HashRefreshToken(raw))
}
