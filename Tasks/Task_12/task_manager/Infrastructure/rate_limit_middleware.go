package Infrastructure

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// RateCounter counts hits on a key. The key expires after ttl.
type RateCounter interface {
	Hit(ctx context.Context, key string, ttl time.Duration) (int64, error)
}

// Hit adds 1 to key and sets the expiry when the key is first created.
func (c *RedisCache) Hit(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()

	count, err := c.client.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if count == 1 {
		if err := c.client.Expire(ctx, key, ttl).Err(); err != nil {
			return 0, err
		}
	}
	return count, nil
}

// RateLimit is a fixed-window limiter: at most limit requests per window for
// each identity. scope keeps separate limiters from sharing counters.
// Logged-in users are identified by user id, everyone else by IP, so put it
// AFTER AuthMiddleware on protected routes.
func RateLimit(counter RateCounter, scope string, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity := "ip:" + c.ClientIP()
		if userID := c.GetString("userID"); userID != "" {
			identity = "user:" + userID
		}

		now := time.Now()
		start := now.Truncate(window)
		key := fmt.Sprintf("rl:%s:%s:%d", scope, identity, start.Unix())

		c.Header("X-RateLimit-Limit", strconv.Itoa(limit))

		count, err := counter.Hit(c.Request.Context(), key, window)
		if err != nil {
			// Fail open: a Redis outage must not take the API down.
			log.Printf("warning: rate limiter unavailable: %v", err)
			c.Next()
			return
		}

		remaining := max(limit-int(count), 0)
		c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))

		if count > int64(limit) {
			retryAfter := int(math.Ceil(start.Add(window).Sub(now).Seconds()))
			c.Header("Retry-After", strconv.Itoa(max(retryAfter, 1)))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests"})
			return
		}
		c.Next()
	}
}
