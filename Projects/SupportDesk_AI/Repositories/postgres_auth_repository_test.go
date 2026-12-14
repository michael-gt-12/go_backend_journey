package repositories

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
)

func TestPostgresAuthRepository_RegisterAndRotateRefreshToken(t *testing.T) {
	pool := openTestPool(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, "TRUNCATE TABLE refresh_tokens, users RESTART IDENTITY CASCADE")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "TRUNCATE TABLE refresh_tokens, users RESTART IDENTITY CASCADE")
	})

	repo := NewPostgresAuthRepository(pool)

	admin, err := repo.RegisterUser(ctx, "admin1", "hash1", false)
	require.NoError(t, err)
	require.Equal(t, domain.RoleAdmin, admin.Role)

	_, err = repo.RegisterUser(ctx, "admin1", "hash1", true)
	require.ErrorIs(t, err, domain.ErrDuplicateUsername)

	agent, err := repo.RegisterUser(ctx, "agent1", "hash2", true)
	require.NoError(t, err)
	require.Equal(t, domain.RoleAgent, agent.Role)

	now := time.Now()
	require.NoError(t, repo.SaveRefreshToken(ctx, domain.RefreshToken{
		TokenHash: "hash_old",
		UserID:    agent.ID,
		ExpiresAt: now.Add(time.Hour),
	}))

	u, err := repo.RotateRefreshToken(ctx, "hash_old", domain.RefreshToken{
		TokenHash: "hash_new",
		ExpiresAt: now.Add(2 * time.Hour),
	}, now)
	require.NoError(t, err)
	require.Equal(t, agent.ID, u.ID)

	// Reusing old token must fail.
	_, err = repo.RotateRefreshToken(ctx, "hash_old", domain.RefreshToken{
		TokenHash: "hash_third",
		ExpiresAt: now.Add(2 * time.Hour),
	}, now)
	require.ErrorIs(t, err, domain.ErrInvalidRefreshToken)

	// Logout deletes new token idempotently.
	require.NoError(t, repo.DeleteRefreshToken(ctx, "hash_new"))
	require.NoError(t, repo.DeleteRefreshToken(ctx, "hash_new"))
}
