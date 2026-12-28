package domain

import (
	"context"
	"time"
)

// LLMClient calls an upstream LLM provider (or deterministic test double).
type LLMClient interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

// RateLimiter enforces per-key request rate limits.
type RateLimiter interface {
	Allow(ctx context.Context, requestID, keyID string) (allowed bool, retryAfterSeconds int)
}

// CircuitBreakerRegistry tracks per-target circuit breaker state.
type CircuitBreakerRegistry interface {
	Allow(target string) bool
	RecordSuccess(target string)
	RecordFailure(target string)
}

// ResponseCache caches deterministic chat responses per tenant.
type ResponseCache interface {
	Get(ctx context.Context, requestID, key string) (ChatResponse, bool)
	Set(ctx context.Context, requestID, key string, resp ChatResponse, ttl time.Duration)
}

// MetricsRecorder records gateway observability metrics without coupling to Prometheus.
type MetricsRecorder interface {
	ObserveRequest(tenantID, model, status string, latencySeconds float64)
	AddTokens(tenantID, model string, inputTokens, outputTokens int)
	IncCacheHit(tenantID, model string)
	IncFallback(alias, fromTarget, toTarget string)
	SetBreakerState(target string, state int)
}

// TenantRepository manages tenants and API keys in persistent storage.
type TenantRepository interface {
	CreateTenant(ctx context.Context, name string, monthlyTokenQuota int64, cacheTTLSeconds int) (Tenant, error)
	GetTenantByID(ctx context.Context, tenantID string) (Tenant, error)
	CreateAPIKey(ctx context.Context, tenantID, keyHash, prefix string) (APIKey, error)
	RevokeAPIKey(ctx context.Context, keyID string) error
	LookupActiveKeyByHash(ctx context.Context, keyHash string) (AuthContext, error)
}

// AliasRepository resolves model aliases to ordered provider/model targets.
type AliasRepository interface {
	GetTargetsByAlias(ctx context.Context, alias string) ([]AliasTarget, error)
}

// UsageRepository records usage events and queries monthly quotas and reports.
type UsageRepository interface {
	RecordUsageEvent(ctx context.Context, event UsageEvent) error
	GetTenantMonthlyTokens(ctx context.Context, tenantID string, monthStart time.Time) (int64, error)
	GetTenantUsage(ctx context.Context, tenantID string, from, to time.Time) ([]ModelUsageSummary, error)
	GetAdminUsage(ctx context.Context, from, to time.Time) ([]AdminUsageSummary, error)
}

// AdminUsecase implements tenant and API-key lifecycle management.
type AdminUsecase interface {
	CreateTenant(ctx context.Context, name string, monthlyTokenQuota int64, cacheTTLSeconds int) (Tenant, error)
	CreateAPIKey(ctx context.Context, tenantID string) (CreatedAPIKey, error)
	RevokeAPIKey(ctx context.Context, keyID string) error
	AuthenticateKey(ctx context.Context, rawKey string) (AuthContext, error)
}

// ChatUsecase validates and routes chat completion requests.
type ChatUsecase interface {
	Chat(ctx context.Context, auth AuthContext, requestID string, req ChatRequest) (ChatResponse, error)
}

// UsageUsecase queries tenant and admin usage summaries.
type UsageUsecase interface {
	GetTenantUsage(ctx context.Context, tenantID string, from, to time.Time) ([]ModelUsageSummary, error)
	GetAdminUsage(ctx context.Context, from, to time.Time) ([]AdminUsageSummary, error)
}
