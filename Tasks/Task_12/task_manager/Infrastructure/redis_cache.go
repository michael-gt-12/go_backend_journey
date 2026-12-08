package Infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// redisTimeout caps how long a request waits on Redis before falling back.
const redisTimeout = 200 * time.Millisecond

// RedisCache implements Repositories.Cache using Redis.
type RedisCache struct {
	client *redis.Client
}

// NewRedisCache builds a client from a URL such as redis://redis:6379/0.
func NewRedisCache(url string) (*RedisCache, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	opts.DialTimeout = redisTimeout
	opts.ReadTimeout = redisTimeout
	opts.WriteTimeout = redisTimeout
	opts.MaxRetries = -1 // no retries: fail fast and use the database
	opts.ContextTimeoutEnabled = true
	return &RedisCache{client: redis.NewClient(opts)}, nil
}

// Get returns (value, true, nil) on a hit and ("", false, nil) on a miss.
func (c *RedisCache) Get(ctx context.Context, key string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	value, err := c.client.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) { // redis.Nil means "key not found"
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (c *RedisCache) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	err := c.client.Set(ctx, key, value, ttl).Err()
	if err != nil {
		return err
	}
	return nil
}

func (c *RedisCache) Delete(ctx context.Context, keys ...string) error {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	if len(keys) == 0 {
		return nil // nothing to delete
	}
	return c.client.Del(ctx, keys...).Err()
}

func (c *RedisCache) Incr(ctx context.Context, key string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	value, err := c.client.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	return value, nil
}

// Client exposes the underlying client so other repositories (refresh tokens)
// can share the same connection pool and timeouts.
func (c *RedisCache) Client() *redis.Client {
	return c.client
}

// Close releases the Redis connections.
func (c *RedisCache) Close() error {
	return c.client.Close()
}
