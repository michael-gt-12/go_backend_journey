package Repositories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"

	"task_manager/Domain"
)

// RefreshTokenRepository stores refresh tokens. Callers always pass the RAW
// token; implementations must store only a hash of it, so a leaked database
// dump cannot be used to log in.
type RefreshTokenRepository interface {
	// Save stores the token for userID; it expires after ttl.
	Save(ctx context.Context, token, userID string, ttl time.Duration) error
	// Consume deletes the token and returns its user ID in one atomic step,
	// so a token can be used only once. Returns Domain.ErrNotFound when the
	// token is unknown, already used or expired.
	Consume(ctx context.Context, token string) (userID string, err error)
	// Delete removes the token. A missing token is not an error.
	Delete(ctx context.Context, token string) error
}

type redisRefreshTokenRepository struct {
	client *redis.Client
}

// NewRedisRefreshTokenRepository stores tokens as refresh:{sha256} -> userID.
func NewRedisRefreshTokenRepository(client *redis.Client) RefreshTokenRepository {
	return &redisRefreshTokenRepository{client: client}
}

// refreshKey hashes the raw token. SHA-256 (not bcrypt) is fine here because
// the token is 32 random bytes: there is nothing to brute-force.
func refreshKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "refresh:" + hex.EncodeToString(sum[:])
}

func (r *redisRefreshTokenRepository) Save(ctx context.Context, token, userID string, ttl time.Duration) error {
	return r.client.Set(ctx, refreshKey(token), userID, ttl).Err()
}

// Consume uses GETDEL: two requests racing with the same token can't both
// win, because Redis runs one command at a time.
func (r *redisRefreshTokenRepository) Consume(ctx context.Context, token string) (string, error) {
	userID, err := r.client.GetDel(ctx, refreshKey(token)).Result()
	if errors.Is(err, redis.Nil) {
		return "", Domain.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return userID, nil
}

func (r *redisRefreshTokenRepository) Delete(ctx context.Context, token string) error {
	return r.client.Del(ctx, refreshKey(token)).Err()
}
