package infrastructure

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// PrometheusMetrics implements domain.MetricsRecorder using a dedicated Prometheus registry.
type PrometheusMetrics struct {
	registry        *prometheus.Registry
	requestsTotal   *prometheus.CounterVec
	requestDuration *prometheus.HistogramVec
	tokensTotal     *prometheus.CounterVec
	cacheHitsTotal  *prometheus.CounterVec
	breakerState    *prometheus.GaugeVec
	fallbacksTotal  *prometheus.CounterVec
}

// NewPrometheusMetrics creates and registers all LLM Gateway Prometheus metrics.
func NewPrometheusMetrics() *PrometheusMetrics {
	reg := prometheus.NewRegistry()

	m := &PrometheusMetrics{
		registry: reg,
		requestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "llmgateway_requests_total",
			Help: "Total authenticated /v1/chat requests by tenant, model, and status.",
		}, []string{"tenant", "model", "status"}),
		requestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "llmgateway_request_duration_seconds",
			Help:    "Latency distribution of /v1/chat requests in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"model", "status"}),
		tokensTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "llmgateway_tokens_total",
			Help: "Total LLM tokens processed by tenant, model, and direction.",
		}, []string{"tenant", "model", "type"}),
		cacheHitsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "llmgateway_cache_hits_total",
			Help: "Total deterministic cache hits by tenant and model.",
		}, []string{"tenant", "model"}),
		breakerState: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "llmgateway_breaker_state",
			Help: "Circuit breaker state per target (0=closed, 1=open, 2=half-open).",
		}, []string{"target"}),
		fallbacksTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "llmgateway_fallbacks_total",
			Help: "Total fallback transitions when a target fails or its breaker is open.",
		}, []string{"alias", "from_target", "to_target"}),
	}

	reg.MustRegister(
		m.requestsTotal,
		m.requestDuration,
		m.tokensTotal,
		m.cacheHitsTotal,
		m.breakerState,
		m.fallbacksTotal,
	)
	return m
}

// Handler returns the HTTP handler for GET /metrics.
func (m *PrometheusMetrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *PrometheusMetrics) ObserveRequest(tenantID, model, status string, latencySeconds float64) {
	if model == "" {
		model = "unknown"
	}
	m.requestsTotal.WithLabelValues(tenantID, model, status).Inc()
	m.requestDuration.WithLabelValues(model, status).Observe(latencySeconds)
}

func (m *PrometheusMetrics) AddTokens(tenantID, model string, inputTokens, outputTokens int) {
	if model == "" {
		model = "unknown"
	}
	if inputTokens > 0 {
		m.tokensTotal.WithLabelValues(tenantID, model, "input").Add(float64(inputTokens))
	}
	if outputTokens > 0 {
		m.tokensTotal.WithLabelValues(tenantID, model, "output").Add(float64(outputTokens))
	}
}

func (m *PrometheusMetrics) IncCacheHit(tenantID, model string) {
	if model == "" {
		model = "unknown"
	}
	m.cacheHitsTotal.WithLabelValues(tenantID, model).Inc()
}

func (m *PrometheusMetrics) IncFallback(alias, fromTarget, toTarget string) {
	m.fallbacksTotal.WithLabelValues(alias, fromTarget, toTarget).Inc()
}

func (m *PrometheusMetrics) SetBreakerState(target string, state int) {
	m.breakerState.WithLabelValues(target).Set(float64(state))
}
