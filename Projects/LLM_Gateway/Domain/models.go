package domain

import "time"

// Tenant represents an isolated application or team owning API keys and quotas.
type Tenant struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	MonthlyTokenQuota int64     `json:"monthly_token_quota"`
	CacheTTLSeconds   int       `json:"cache_ttl_seconds"`
	CreatedAt         time.Time `json:"created_at"`
}

// APIKey represents stored metadata for an application API key (never the raw secret).
type APIKey struct {
	ID        string     `json:"id"`
	TenantID  string     `json:"tenant_id"`
	Prefix    string     `json:"prefix"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

// CreatedAPIKey is returned once when a new key is issued.
type CreatedAPIKey struct {
	APIKey
	Key string `json:"key"`
}

// AuthContext holds the authenticated tenant and key identifiers for a request.
type AuthContext struct {
	TenantID string
	KeyID    string
}

// AliasTarget is a single ordered provider+model entry for a model alias.
type AliasTarget struct {
	Alias              string
	Position           int
	Provider           string
	Model              string
	InputPricePerMTok  float64
	OutputPricePerMTok float64
}

// Message is a single chat turn in a provider request.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Request is the normalized provider-agnostic chat completion request.
type Request struct {
	Model       string
	Messages    []Message
	Temperature float64
	MaxTokens   int
}

// Response is the normalized provider-agnostic chat completion response.
type Response struct {
	Content      string
	Model        string
	InputTokens  int
	OutputTokens int
}

// ChatRequest is the external payload accepted by POST /v1/chat.
type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature *float64  `json:"temperature"`
	MaxTokens   *int      `json:"max_tokens"`
}

// UsageSummary reports input and output tokens for a chat response.
type UsageSummary struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// ChatResponse is the external payload returned by POST /v1/chat.
type ChatResponse struct {
	ID       string       `json:"id"`
	Content  string       `json:"content"`
	Model    string       `json:"model"`
	Provider string       `json:"provider"`
	Usage    UsageSummary `json:"usage"`
	Cached   bool         `json:"cached"`
}

// UsageEvent represents a single authenticated /v1/chat outcome recorded in Postgres.
type UsageEvent struct {
	RequestID    string
	TenantID     string
	KeyID        string
	Alias        string
	Provider     string
	Model        string
	InputTokens  int
	OutputTokens int
	CostMicroUSD int64
	LatencyMS    int
	Status       string
	CacheHit     bool
}

// ModelUsageSummary aggregates usage totals for a model within a time range.
type ModelUsageSummary struct {
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Requests     int64  `json:"requests"`
	CacheHits    int64  `json:"cache_hits"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
	CostMicroUSD int64  `json:"cost_microusd"`
}

// AdminUsageSummary aggregates usage totals per tenant and model within a time range.
type AdminUsageSummary struct {
	TenantID     string `json:"tenant_id"`
	TenantName   string `json:"tenant_name"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Requests     int64  `json:"requests"`
	CacheHits    int64  `json:"cache_hits"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
	CostMicroUSD int64  `json:"cost_microusd"`
}
