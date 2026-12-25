package infrastructure

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBreakerRegistry_TransitionsAndLogs(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	reg := NewBreakerRegistry(2, 30*time.Second, logger)
	reg.now = func() time.Time { return now }

	target := "gemini:primary"
	require.True(t, reg.Allow(target))
	require.Equal(t, "closed", reg.State(target))

	// 2 consecutive failures open the breaker.
	reg.RecordFailure(target)
	require.Equal(t, "closed", reg.State(target))
	reg.RecordFailure(target)
	require.Equal(t, "open", reg.State(target))
	require.False(t, reg.Allow(target))

	// Advance past cooldown -> half-open allows exactly 1 trial request.
	now = now.Add(31 * time.Second)
	require.True(t, reg.Allow(target))
	require.Equal(t, "half-open", reg.State(target))
	require.False(t, reg.Allow(target)) // concurrent second request blocked while trial in flight

	// Trial failure re-opens breaker; trial success closes it.
	reg.RecordFailure(target)
	require.Equal(t, "open", reg.State(target))

	now = now.Add(31 * time.Second)
	require.True(t, reg.Allow(target))
	reg.RecordSuccess(target)
	require.Equal(t, "closed", reg.State(target))
	require.True(t, reg.Allow(target))

	logs := logBuf.String()
	require.Contains(t, logs, "circuit breaker state changed")
	require.Contains(t, logs, `"from":"closed","to":"open"`)
	require.Contains(t, logs, `"from":"open","to":"half-open"`)
	require.Contains(t, logs, `"from":"half-open","to":"closed"`)
}
