package Infrastructure

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests run the real RedisCache (go-redis client, INCR + EXPIRE) against
// miniredis, an in-memory Redis server. Unlike fakeCounter, this checks that
// the key really expires and the counter really resets.

func newMiniredisCache(t *testing.T) (*miniredis.Miniredis, *RedisCache) {
	t.Helper()
	mr := miniredis.RunT(t)
	c, err := NewRedisCache("redis://" + mr.Addr())
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return mr, c
}

// limitedRouter allows 60 requests per window. A one-hour window means the
// test can't accidentally cross a window boundary while it runs.
func limitedRouter(counter RateCounter) func() *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/", RateLimit(counter, "test", 60, time.Hour), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	return func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		return w
	}
}

func TestRateLimitWithRedis_61stRequestIsBlocked(t *testing.T) {
	mr, cache := newMiniredisCache(t)
	do := limitedRouter(cache)

	for i := 1; i <= 60; i++ {
		require.Equal(t, http.StatusOK, do().Code, "request %d should pass", i)
	}

	blocked := do()
	assert.Equal(t, http.StatusTooManyRequests, blocked.Code)
	assert.Equal(t, "0", blocked.Header().Get("X-RateLimit-Remaining"))
	assert.NotEmpty(t, blocked.Header().Get("Retry-After"))

	// The counter key must have a TTL, otherwise the user is blocked forever.
	keys := mr.Keys()
	require.Len(t, keys, 1)
	assert.Positive(t, mr.TTL(keys[0]))

	// Jump past the window: the key expires and requests are allowed again.
	mr.FastForward(time.Hour + time.Second)
	assert.Equal(t, http.StatusOK, do().Code)
}

func TestRateLimitWithRedis_FailsOpenFast(t *testing.T) {
	mr, cache := newMiniredisCache(t)
	do := limitedRouter(cache)
	require.Equal(t, http.StatusOK, do().Code)

	mr.Close() // Redis goes down

	start := time.Now()
	w := do()
	elapsed := time.Since(start)

	assert.Equal(t, http.StatusOK, w.Code, "limiter must fail open")
	assert.Less(t, elapsed, time.Second, "fail-open must not hang (Day 37 took 21s)")
}
