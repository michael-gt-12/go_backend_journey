package infrastructure

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

const redisRateLimitTimeout = 200 * time.Millisecond

// RedisRateLimiter implements a fixed-window per-minute rate limiter in Redis.
// It fails open when Redis is unreachable or times out (FR-18).
type RedisRateLimiter struct {
	client *redis.Client
	rpm    int64
	logger *slog.Logger
	now    func() time.Time
}

// NewRedisRateLimiter constructs a RedisRateLimiter. rpm <= 0 disables limiting.
func NewRedisRateLimiter(client *redis.Client, rpm int, logger *slog.Logger) *RedisRateLimiter {
	if logger == nil {
		logger = slog.Default()
	}
	return &RedisRateLimiter{
		client: client,
		rpm:    int64(rpm),
		logger: logger,
		now:    time.Now,
	}
}

// Allow checks and increments the fixed-window counter for keyID.
func (r *RedisRateLimiter) Allow(ctx context.Context, requestID, keyID string) (bool, int) {
	if r.rpm <= 0 || r.client == nil {
		return true, 0
	}

	now := r.now().UTC()
	windowStart := now.Truncate(time.Minute)
	redisKey := fmt.Sprintf("ratelimit:%s:%d", keyID, windowStart.Unix())

	rCtx, cancel := context.WithTimeout(ctx, redisRateLimitTimeout)
	defer cancel()

	pipe := r.client.TxPipeline()
	incr := pipe.Incr(rCtx, redisKey)
	pipe.Expire(rCtx, redisKey, 65*time.Second)
	if _, err := pipe.Exec(rCtx); err != nil {
		r.logger.Warn("redis rate limiter unavailable; failing open",
			"request_id", requestID,
			"error", err.Error(),
		)
		return true, 0
	}

	if incr.Val() > r.rpm {
		retryAfter := int(windowStart.Add(time.Minute).Sub(now).Seconds()) + 1
		if retryAfter < 1 {
			retryAfter = 1
		}
		return false, retryAfter
	}
	return true, 0
}
