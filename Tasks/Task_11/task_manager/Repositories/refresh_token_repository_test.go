package Repositories_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"task_manager/Domain"
	"task_manager/Repositories"
)

const weekTTL = 7 * 24 * time.Hour

// newRefreshRepo starts an in-memory Redis (miniredis) for one test.
// miniredis speaks the real Redis protocol, so go-redis can't tell the difference,
// and FastForward lets us "wait" 7 days in a microsecond.
func newRefreshRepo(t *testing.T) (*miniredis.Miniredis, Repositories.RefreshTokenRepository) {
	t.Helper()
	mr := miniredis.RunT(t) // stopped automatically when the test ends
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return mr, Repositories.NewRedisRefreshTokenRepository(client)
}

func TestRefreshTokenStoredOnlyAsHash(t *testing.T) {
	mr, repo := newRefreshRepo(t)
	raw := "raw-token-value"

	require.NoError(t, repo.Save(t.Context(), raw, "u1", weekTTL))

	sum := sha256.Sum256([]byte(raw))
	wantKey := "refresh:" + hex.EncodeToString(sum[:])

	assert.Equal(t, []string{wantKey}, mr.Keys())
	for _, k := range mr.Keys() {
		assert.False(t, strings.Contains(k, raw), "raw token leaked into key %q", k)
	}
	value, err := mr.Get(wantKey)
	require.NoError(t, err)
	assert.Equal(t, "u1", value)
	assert.Equal(t, weekTTL, mr.TTL(wantKey))
}

func TestRefreshTokenCanBeConsumedOnlyOnce(t *testing.T) {
	_, repo := newRefreshRepo(t)
	require.NoError(t, repo.Save(t.Context(), "rt-1", "u1", weekTTL))

	userID, err := repo.Consume(t.Context(), "rt-1")
	require.NoError(t, err)
	assert.Equal(t, "u1", userID)

	_, err = repo.Consume(t.Context(), "rt-1") // replay after rotation
	assert.ErrorIs(t, err, Domain.ErrNotFound)
}

func TestRefreshTokenDelete(t *testing.T) {
	mr, repo := newRefreshRepo(t)
	require.NoError(t, repo.Save(t.Context(), "rt-1", "u1", weekTTL))

	require.NoError(t, repo.Delete(t.Context(), "rt-1"))
	assert.Empty(t, mr.Keys())

	// Deleting again (double logout) is not an error.
	require.NoError(t, repo.Delete(t.Context(), "rt-1"))

	_, err := repo.Consume(t.Context(), "rt-1")
	assert.ErrorIs(t, err, Domain.ErrNotFound)
}

func TestRefreshTokenExpires(t *testing.T) {
	mr, repo := newRefreshRepo(t)
	require.NoError(t, repo.Save(t.Context(), "rt-1", "u1", weekTTL))

	mr.FastForward(weekTTL - time.Second) // still valid one second before expiry
	assert.Len(t, mr.Keys(), 1)

	mr.FastForward(2 * time.Second) // now past the TTL
	_, err := repo.Consume(t.Context(), "rt-1")
	assert.ErrorIs(t, err, Domain.ErrNotFound)
}
