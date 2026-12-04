package Repositories

import (
	"context"
	"time"
)

// Cache is a small key-value store used to speed up expensive reads.
type cache interface {
	// Get returns the value for key. found is false when the key does not exist.
	Get(ctx context.Context, key string) (value string, found bool, err error)
	// Set stores value under key; it expires after ttl.
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	// Delete removes the given keys. Missing keys are not an error.
	Delete(ctx context.Context, keys ...string) error
	// Incr atomically adds 1 to the number at key and returns the new value.
	Incr(ctx context.Context, key string) (int64, error)
}
