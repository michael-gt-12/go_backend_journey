package Mocks

import (
	"context"
	"time"

	"github.com/stretchr/testify/mock"
)

// CacheMock is a testify mock for the cache used by the cached task repository.
type CacheMock struct {
	mock.Mock
}

func (m *CacheMock) Get(ctx context.Context, key string) (string, bool, error) {
	a := m.Called(ctx, key)
	return a.String(0), a.Bool(1), a.Error(2)
}

func (m *CacheMock) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return m.Called(ctx, key, value, ttl).Error(0)
}

// Delete receives the keys as one []string argument, so expectations look
// like: On("Delete", mock.Anything, []string{"task:t1"}).
func (m *CacheMock) Delete(ctx context.Context, keys ...string) error {
	return m.Called(ctx, keys).Error(0)
}

func (m *CacheMock) Incr(ctx context.Context, key string) (int64, error) {
	a := m.Called(ctx, key)
	return a.Get(0).(int64), a.Error(1)
}
