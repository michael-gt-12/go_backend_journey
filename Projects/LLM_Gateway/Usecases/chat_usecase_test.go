package usecases

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "llmgateway/Domain"
	infrastructure "llmgateway/Infrastructure"
)

type stubAliasRepo struct {
	targets map[string][]domain.AliasTarget
}

func (s *stubAliasRepo) GetTargetsByAlias(_ context.Context, alias string) ([]domain.AliasTarget, error) {
	return s.targets[alias], nil
}

type stubErrClient struct {
	err error
}

func (s *stubErrClient) Complete(_ context.Context, _ domain.Request) (domain.Response, error) {
	return domain.Response{}, s.err
}

type stubLimiter struct {
	allowed    bool
	retryAfter int
}

func (s stubLimiter) Allow(_ context.Context, _, _ string) (bool, int) {
	return s.allowed, s.retryAfter
}

type stubTenantRepo struct {
	tenant domain.Tenant
}

func (s stubTenantRepo) CreateTenant(context.Context, string, int64, int) (domain.Tenant, error) {
	return domain.Tenant{}, nil
}
func (s stubTenantRepo) GetTenantByID(context.Context, string) (domain.Tenant, error) {
	return s.tenant, nil
}
func (s stubTenantRepo) CreateAPIKey(context.Context, string, string, string) (domain.APIKey, error) {
	return domain.APIKey{}, nil
}
func (s stubTenantRepo) RevokeAPIKey(context.Context, string) error { return nil }
func (s stubTenantRepo) LookupActiveKeyByHash(context.Context, string) (domain.AuthContext, error) {
	return domain.AuthContext{}, nil
}

type memUsageRepo struct {
	events      []domain.UsageEvent
	monthlyUsed int64
}

func (m *memUsageRepo) RecordUsageEvent(_ context.Context, e domain.UsageEvent) error {
	m.events = append(m.events, e)
	return nil
}
func (m *memUsageRepo) GetTenantMonthlyTokens(context.Context, string, time.Time) (int64, error) {
	return m.monthlyUsed, nil
}
func (m *memUsageRepo) GetTenantUsage(context.Context, string, time.Time, time.Time) ([]domain.ModelUsageSummary, error) {
	return nil, nil
}
func (m *memUsageRepo) GetAdminUsage(context.Context, time.Time, time.Time) ([]domain.AdminUsageSummary, error) {
	return nil, nil
}

func TestChatUsecase_RoutingAndValidation(t *testing.T) {
	aliases := &stubAliasRepo{
		targets: map[string][]domain.AliasTarget{
			"chat-fake": {{Alias: "chat-fake", Position: 1, Provider: "fake", Model: "fake", InputPricePerMTok: 1.0, OutputPricePerMTok: 2.0}},
			"chat-perm": {{Alias: "chat-perm", Position: 1, Provider: "perm", Model: "bad"}},
			"chat-down": {{Alias: "chat-down", Position: 1, Provider: "down", Model: "slow"}},
		},
	}
	clients := map[string]domain.LLMClient{
		"fake": infrastructure.NewFakeClient(),
		"perm": &stubErrClient{err: domain.NewPermanentError(400, "bad prompt", nil)},
		"down": &stubErrClient{err: domain.NewRetryableError(503, "provider overloaded", nil)},
	}
	usageRepo := &memUsageRepo{}
	tenantRepo := stubTenantRepo{tenant: domain.Tenant{ID: "t1", MonthlyTokenQuota: 10000}}
	uc := NewChatUsecase(aliases, tenantRepo, usageRepo, stubLimiter{allowed: true}, nil, nil, nil, clients, ChatConfig{MaxOutputTokens: 1024, RetryBaseDelay: time.Millisecond})
	auth := domain.AuthContext{TenantID: "t1", KeyID: "k1"}

	t.Run("routes valid request to first target", func(t *testing.T) {
		resp, err := uc.Chat(context.Background(), auth, "req_1", domain.ChatRequest{
			Model:    "chat-fake",
			Messages: []domain.Message{{Role: "user", Content: "ping"}},
		})
		require.NoError(t, err)
		require.Equal(t, "req_1", resp.ID)
		require.Equal(t, "fake", resp.Provider)
		require.Equal(t, "fake", resp.Model)
		require.Contains(t, resp.Content, "ping")
		require.Greater(t, resp.Usage.InputTokens, 0)
	})

	t.Run("unknown alias returns ErrUnknownAlias", func(t *testing.T) {
		_, err := uc.Chat(context.Background(), auth, "req_2", domain.ChatRequest{
			Model:    "unknown-model",
			Messages: []domain.Message{{Role: "user", Content: "ping"}},
		})
		require.ErrorIs(t, err, domain.ErrUnknownAlias)
	})

	t.Run("validation rejects missing user, invalid role, bad temperature, excessive max_tokens", func(t *testing.T) {
		badTemp := 2.5
		badMax := 2048
		cases := []domain.ChatRequest{
			{Model: "chat-fake", Messages: []domain.Message{{Role: "system", Content: "only system"}}},
			{Model: "chat-fake", Messages: []domain.Message{{Role: "tool", Content: "bad role"}, {Role: "user", Content: "hi"}}},
			{Model: "chat-fake", Messages: []domain.Message{{Role: "user", Content: "hi"}}, Temperature: &badTemp},
			{Model: "chat-fake", Messages: []domain.Message{{Role: "user", Content: "hi"}}, MaxTokens: &badMax},
		}
		for _, tc := range cases {
			_, err := uc.Chat(context.Background(), auth, "req_v", tc)
			require.ErrorIs(t, err, domain.ErrInvalidInput)
		}
	})

	t.Run("maps permanent error to ErrInvalidInput and retryable to ErrUpstreamUnavailable", func(t *testing.T) {
		_, err := uc.Chat(context.Background(), auth, "req_p", domain.ChatRequest{
			Model:    "chat-perm",
			Messages: []domain.Message{{Role: "user", Content: "hi"}},
		})
		require.ErrorIs(t, err, domain.ErrInvalidInput)

		_, err = uc.Chat(context.Background(), auth, "req_d", domain.ChatRequest{
			Model:    "chat-down",
			Messages: []domain.Message{{Role: "user", Content: "hi"}},
		})
		require.ErrorIs(t, err, domain.ErrUpstreamUnavailable)
	})

	t.Run("rate limit and quota exceeded record usage events", func(t *testing.T) {
		rlUsage := &memUsageRepo{}
		rlUC := NewChatUsecase(aliases, tenantRepo, rlUsage, stubLimiter{allowed: false, retryAfter: 12}, nil, nil, nil, clients, ChatConfig{MaxOutputTokens: 1024, RetryBaseDelay: time.Millisecond})
		_, err := rlUC.Chat(context.Background(), auth, "req_rl", domain.ChatRequest{
			Model:    "chat-fake",
			Messages: []domain.Message{{Role: "user", Content: "hi"}},
		})
		var rlErr *domain.RateLimitError
		require.ErrorAs(t, err, &rlErr)
		require.Equal(t, 12, rlErr.RetryAfterSeconds)
		require.Len(t, rlUsage.events, 1)
		require.Equal(t, "rate_limited", rlUsage.events[0].Status)

		qUsage := &memUsageRepo{monthlyUsed: 10000}
		qUC := NewChatUsecase(aliases, tenantRepo, qUsage, stubLimiter{allowed: true}, nil, nil, nil, clients, ChatConfig{MaxOutputTokens: 1024, RetryBaseDelay: time.Millisecond})
		_, err = qUC.Chat(context.Background(), auth, "req_q", domain.ChatRequest{
			Model:    "chat-fake",
			Messages: []domain.Message{{Role: "user", Content: "hi"}},
		})
		require.ErrorIs(t, err, domain.ErrQuotaExceeded)
		require.Len(t, qUsage.events, 1)
		require.Equal(t, "quota_exceeded", qUsage.events[0].Status)
	})
}
