package domain

import "context"

// LLMClient calls an upstream LLM provider (or deterministic test double).
type LLMClient interface {
	Complete(ctx context.Context, req Request) (Response, error)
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
