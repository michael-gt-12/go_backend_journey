package infrastructure

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPrometheusMetrics_ExposesAllRequiredMetrics(t *testing.T) {
	m := NewPrometheusMetrics()
	m.ObserveRequest("tenant-1", "gemini-3.5-flash-lite", "success", 0.25)
	m.AddTokens("tenant-1", "gemini-3.5-flash-lite", 12, 34)
	m.IncCacheHit("tenant-1", "gemini-3.5-flash-lite")
	m.IncFallback("chat-default", "gemini:gemini-3.5-flash-lite", "gemini:gemini-2.5-flash")
	m.SetBreakerState("gemini:gemini-3.5-flash-lite", 1)

	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, w.Code)

	body := w.Body.String()
	require.Contains(t, body, "llmgateway_requests_total")
	require.Contains(t, body, "llmgateway_request_duration_seconds")
	require.Contains(t, body, "llmgateway_tokens_total")
	require.Contains(t, body, "llmgateway_cache_hits_total")
	require.Contains(t, body, "llmgateway_breaker_state")
	require.Contains(t, body, "llmgateway_fallbacks_total")
}
