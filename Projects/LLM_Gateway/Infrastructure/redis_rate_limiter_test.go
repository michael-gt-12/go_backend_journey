package infrastructure

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestRedisRateLimiter_FailOpenWhenRedisDown(t *testing.T) {
	badClient := redis.NewClient(&redis.Options{Addr: "127.0.0.1:63999"})
	defer badClient.Close()

	limiter := NewRedisRateLimiter(badClient, 2, nil)
	start := time.Now()
	allowed, retryAfter := limiter.Allow(context.Background(), "req_down", "key_1")
	elapsed := time.Since(start)

	require.True(t, allowed)
	require.Equal(t, 0, retryAfter)
	require.Less(t, elapsed, time.Second)
}

func TestRedisRateLimiter_Integration(t *testing.T) {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		t.Skip("REDIS_URL not set; skipping Redis rate limiter integration test")
	}

	opts, err := redis.ParseURL(redisURL)
	require.NoError(t, err)
	client := redis.NewClient(opts)
	defer client.Close()

	ctx := context.Background()
	require.NoError(t, client.FlushDB(ctx).Err())

	limiter := NewRedisRateLimiter(client, 2, nil)

	ok1, _ := limiter.Allow(ctx, "req_1", "key_test")
	ok2, _ := limiter.Allow(ctx, "req_2", "key_test")
	ok3, retryAfter := limiter.Allow(ctx, "req_3", "key_test")

	require.True(t, ok1)
	require.True(t, ok2)
	require.False(t, ok3)
	require.GreaterOrEqual(t, retryAfter, 1)
}
