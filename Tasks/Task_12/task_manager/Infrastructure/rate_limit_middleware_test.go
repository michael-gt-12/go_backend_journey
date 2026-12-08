package Infrastructure

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

type fakeCounter struct {
	count int64
	err   error
}

func (f *fakeCounter) Hit(context.Context, string, time.Duration) (int64, error) {
	f.count++
	return f.count, f.err
}

func serveLimited(counter RateCounter) func() *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	// A one-hour window makes it very unlikely that the test crosses a boundary.
	r.GET("/", RateLimit(counter, "test", 2, time.Hour), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	return func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		return w
	}
}

func TestRateLimitBlocksOverLimit(t *testing.T) {
	do := serveLimited(&fakeCounter{})

	assert.Equal(t, http.StatusOK, do().Code)
	second := do()
	assert.Equal(t, http.StatusOK, second.Code)
	assert.Equal(t, "0", second.Header().Get("X-RateLimit-Remaining"))

	third := do()
	assert.Equal(t, http.StatusTooManyRequests, third.Code)
	assert.NotEmpty(t, third.Header().Get("Retry-After"))
	assert.JSONEq(t, `{"error":"too many requests"}`, third.Body.String())
}

func TestRateLimitFailsOpen(t *testing.T) {
	do := serveLimited(&fakeCounter{err: errors.New("redis down")})

	assert.Equal(t, http.StatusOK, do().Code)
}
