package usecases

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "llmgateway/Domain"
)

type memCache struct {
	mu    sync.Mutex
	items map[string]domain.ChatResponse
}

func newMemCache() *memCache {
	return &memCache{items: make(map[string]domain.ChatResponse)}
}

func (m *memCache) Get(_ context.Context, _, key string) (domain.ChatResponse, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.items[key]
	return v, ok
}

func (m *memCache) Set(_ context.Context, _, key string, resp domain.ChatResponse, ttl time.Duration) {
	if ttl <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[key] = resp
}

type countingClient struct {
	mu    sync.Mutex
	calls int
}

func (c *countingClient) Complete(_ context.Context, req domain.Request) (domain.Response, error) {
	c.mu.Lock()
	c.calls++
	n := c.calls
	c.mu.Unlock()
	return domain.Response{
		Content:      req.Messages[len(req.Messages)-1].Content + " #" + string(rune('0'+n)),
		Model:        req.Model,
		InputTokens:  10,
		OutputTokens: 20,
	}, nil
}

func (c *countingClient) Calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

type multiTenantRepo struct {
	stubTenantRepo
	tenants map[string]domain.Tenant
}

func (m multiTenantRepo) GetTenantByID(_ context.Context, id string) (domain.Tenant, error) {
	t, ok := m.tenants[id]
	if !ok {
		return domain.Tenant{}, domain.ErrNotFound
	}
	return t, nil
}

type countingLimiter struct {
	mu    sync.Mutex
	calls int
	limit int
}

func (l *countingLimiter) Allow(_ context.Context, _, _ string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.limit > 0 && l.calls > l.limit {
		return false, 30
	}
	return true, 0
}

func TestChatUsecase_CacheTenantIsolationAndCeilings(t *testing.T) {
	aliases := &stubAliasRepo{
		targets: map[string][]domain.AliasTarget{
			"chat-fake": {{
				Alias: "chat-fake", Position: 1, Provider: "fake", Model: "fake",
				InputPricePerMTok: 100.0, OutputPricePerMTok: 500.0,
			}},
		},
	}
	tenants := multiTenantRepo{
		tenants: map[string]domain.Tenant{
			"tenant-a": {ID: "tenant-a", MonthlyTokenQuota: 1000, CacheTTLSeconds: 60},
			"tenant-b": {ID: "tenant-b", MonthlyTokenQuota: 1000, CacheTTLSeconds: 60},
			"tenant-0": {ID: "tenant-0", MonthlyTokenQuota: 1000, CacheTTLSeconds: 0},
		},
	}

	t.Run("cache hit returns 0 tokens, 0 cost, normalizes CRLF, counts rate limit, and isolates tenants", func(t *testing.T) {
		client := &countingClient{}
		cache := newMemCache()
		usageRepo := &memUsageRepo{}
		limiter := &countingLimiter{limit: 10}

		uc := NewChatUsecase(aliases, tenants, usageRepo, limiter, nil, cache, nil, map[string]domain.LLMClient{
			"fake": client,
		}, ChatConfig{MaxOutputTokens: 512, MaxPromptChars: 1000, MaxRequestCostUSD: 1.0, RetryBaseDelay: time.Millisecond})

		// 1st request from Tenant A -> MISS.
		resp1, err := uc.Chat(context.Background(), domain.AuthContext{TenantID: "tenant-a", KeyID: "ka"}, "req_1", domain.ChatRequest{
			Model:    "chat-fake",
			Messages: []domain.Message{{Role: "user", Content: "hello\r\nworld"}},
		})
		require.NoError(t, err)
		require.False(t, resp1.Cached)
		require.Equal(t, 1, client.Calls())

		// 2nd identical request (with whitespace + \n normalized) from Tenant A -> HIT.
		resp2, err := uc.Chat(context.Background(), domain.AuthContext{TenantID: "tenant-a", KeyID: "ka"}, "req_2", domain.ChatRequest{
			Model:    "chat-fake",
			Messages: []domain.Message{{Role: "user", Content: "  hello\nworld  "}},
		})
		require.NoError(t, err)
		require.True(t, resp2.Cached)
		require.Equal(t, "req_2", resp2.ID)
		require.Equal(t, resp1.Content, resp2.Content)
		require.Equal(t, 1, client.Calls()) // provider NOT called again
		require.Equal(t, 2, limiter.calls)  // rate limit STILL counted on cache hit

		require.Len(t, usageRepo.events, 2)
		require.Equal(t, "cache_hit", usageRepo.events[1].Status)
		require.True(t, usageRepo.events[1].CacheHit)
		require.Equal(t, 0, usageRepo.events[1].InputTokens)
		require.Equal(t, 0, usageRepo.events[1].OutputTokens)
		require.Equal(t, int64(0), usageRepo.events[1].CostMicroUSD)

		// Tenant B sending exact same prompt NEVER receives Tenant A's cached answer (FR-35).
		respB, err := uc.Chat(context.Background(), domain.AuthContext{TenantID: "tenant-b", KeyID: "kb"}, "req_3", domain.ChatRequest{
			Model:    "chat-fake",
			Messages: []domain.Message{{Role: "user", Content: "hello\nworld"}},
		})
		require.NoError(t, err)
		require.False(t, respB.Cached)
		require.Equal(t, 2, client.Calls())
	})

	t.Run("temperature > 0 or cache_ttl_seconds == 0 bypasses cache", func(t *testing.T) {
		client := &countingClient{}
		cache := newMemCache()
		uc := NewChatUsecase(aliases, tenants, &memUsageRepo{}, nil, nil, cache, nil, map[string]domain.LLMClient{
			"fake": client,
		}, ChatConfig{MaxOutputTokens: 512, MaxRequestCostUSD: 1.0, RetryBaseDelay: time.Millisecond})

		temp := 0.7
		_, err := uc.Chat(context.Background(), domain.AuthContext{TenantID: "tenant-a", KeyID: "ka"}, "r1", domain.ChatRequest{
			Model:       "chat-fake",
			Messages:    []domain.Message{{Role: "user", Content: "hi"}},
			Temperature: &temp,
		})
		require.NoError(t, err)
		_, err = uc.Chat(context.Background(), domain.AuthContext{TenantID: "tenant-a", KeyID: "ka"}, "r2", domain.ChatRequest{
			Model:       "chat-fake",
			Messages:    []domain.Message{{Role: "user", Content: "hi"}},
			Temperature: &temp,
		})
		require.NoError(t, err)
		require.Equal(t, 2, client.Calls())

		// Tenant with CacheTTLSeconds == 0 also bypasses cache.
		_, err = uc.Chat(context.Background(), domain.AuthContext{TenantID: "tenant-0", KeyID: "k0"}, "r3", domain.ChatRequest{
			Model:    "chat-fake",
			Messages: []domain.Message{{Role: "user", Content: "hi"}},
		})
		require.NoError(t, err)
		_, err = uc.Chat(context.Background(), domain.AuthContext{TenantID: "tenant-0", KeyID: "k0"}, "r4", domain.ChatRequest{
			Model:    "chat-fake",
			Messages: []domain.Message{{Role: "user", Content: "hi"}},
		})
		require.NoError(t, err)
		require.Equal(t, 4, client.Calls())
	})

	t.Run("size ceiling (FR-10) and cost ceiling (FR-11) reject before provider call", func(t *testing.T) {
		client := &countingClient{}
		uc := NewChatUsecase(aliases, tenants, &memUsageRepo{}, nil, nil, nil, nil, map[string]domain.LLMClient{
			"fake": client,
		}, ChatConfig{
			MaxOutputTokens:   1000,
			MaxPromptChars:    5,
			MaxRequestCostUSD: 0.05,
			RetryBaseDelay:    time.Millisecond,
		})

		// 6 Amharic runes (> 5 MaxPromptChars) -> ErrPromptTooLarge (413).
		_, err := uc.Chat(context.Background(), domain.AuthContext{TenantID: "tenant-a", KeyID: "ka"}, "r_size", domain.ChatRequest{
			Model:    "chat-fake",
			Messages: []domain.Message{{Role: "user", Content: strings.Repeat("ሀ", 6)}},
		})
		require.ErrorIs(t, err, domain.ErrPromptTooLarge)
		require.Equal(t, 0, client.Calls())

		// 1000 max_tokens * $500/MTok = $0.50 > $0.05 MaxRequestCostUSD -> ErrCostExceeded (400).
		maxTok := 1000
		_, err = uc.Chat(context.Background(), domain.AuthContext{TenantID: "tenant-a", KeyID: "ka"}, "r_cost", domain.ChatRequest{
			Model:     "chat-fake",
			Messages:  []domain.Message{{Role: "user", Content: "hi"}},
			MaxTokens: &maxTok,
		})
		require.ErrorIs(t, err, domain.ErrCostExceeded)
		require.Equal(t, 0, client.Calls())
	})
}
