package infrastructure

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	domain "llmgateway/Domain"
)

func TestRedisCache_FailOpenWhenRedisDown(t *testing.T) {
	badClient := redis.NewClient(&redis.Options{Addr: "127.0.0.1:63999"})
	defer badClient.Close()

	cache := NewRedisCache(badClient, nil)
	resp, hit := cache.Get(context.Background(), "req_1", "cache:t1:abc")
	require.False(t, hit)
	require.Empty(t, resp.Content)
}

func TestRedisCache_Integration(t *testing.T) {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		t.Skip("REDIS_URL not set; skipping Redis cache integration test")
	}

	opts, err := redis.ParseURL(redisURL)
	require.NoError(t, err)
	client := redis.NewClient(opts)
	defer client.Close()

	ctx := context.Background()
	require.NoError(t, client.FlushDB(ctx).Err())

	cache := NewRedisCache(client, nil)
	want := domain.ChatResponse{
		Content:  "cached answer",
		Model:    "fake",
		Provider: "fake",
		Usage:    domain.UsageSummary{InputTokens: 4, OutputTokens: 6},
	}

	cache.Set(ctx, "req_set", "cache:tenantA:hash1", want, 5*time.Second)

	got, hit := cache.Get(ctx, "req_get", "cache:tenantA:hash1")
	require.True(t, hit)
	require.Equal(t, want.Content, got.Content)

	_, missB := cache.Get(ctx, "req_get_b", "cache:tenantB:hash1")
	require.False(t, missB)
}
