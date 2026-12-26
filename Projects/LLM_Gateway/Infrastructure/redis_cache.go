package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	domain "llmgateway/Domain"
)

const redisCacheTimeout = 200 * time.Millisecond

// RedisCache stores deterministic chat responses in Redis with per-tenant keys.
type RedisCache struct {
	client *redis.Client
	logger *slog.Logger
}

// NewRedisCache constructs a RedisCache.
func NewRedisCache(client *redis.Client, logger *slog.Logger) *RedisCache {
	if logger == nil {
		logger = slog.Default()
	}
	return &RedisCache{
		client: client,
		logger: logger,
	}
}

func (c *RedisCache) Get(ctx context.Context, requestID, key string) (domain.ChatResponse, bool) {
	if c.client == nil {
		return domain.ChatResponse{}, false
	}

	rCtx, cancel := context.WithTimeout(ctx, redisCacheTimeout)
	defer cancel()

	raw, err := c.client.Get(rCtx, key).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			c.logger.Warn("redis cache get failed", "request_id", requestID, "error", err.Error())
		}
		return domain.ChatResponse{}, false
	}

	var resp domain.ChatResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		c.logger.Warn("redis cache decode failed", "request_id", requestID, "error", err.Error())
		return domain.ChatResponse{}, false
	}
	return resp, true
}

func (c *RedisCache) Set(ctx context.Context, requestID, key string, resp domain.ChatResponse, ttl time.Duration) {
	if c.client == nil || ttl <= 0 {
		return
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		return
	}

	rCtx, cancel := context.WithTimeout(ctx, redisCacheTimeout)
	defer cancel()

	if err := c.client.Set(rCtx, key, raw, ttl).Err(); err != nil {
		c.logger.Warn("redis cache set failed", "request_id", requestID, "error", err.Error())
	}
}
