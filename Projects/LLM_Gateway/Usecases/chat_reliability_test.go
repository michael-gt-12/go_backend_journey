package usecases

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "llmgateway/Domain"
	infrastructure "llmgateway/Infrastructure"
)

func TestChatUsecase_RetriesFallbackAndCircuitBreaker(t *testing.T) {
	auth := domain.AuthContext{TenantID: "t1", KeyID: "k1"}
	tenantRepo := stubTenantRepo{tenant: domain.Tenant{ID: "t1", MonthlyTokenQuota: 100000}}

	t.Run("retries transient failures and succeeds before max attempts", func(t *testing.T) {
		flaky := infrastructure.NewFlakyClient(infrastructure.FlakyConfig{
			FailFirstN: 2,
			FailErr:    domain.NewRetryableError(503, "temp outage", nil),
		})
		aliases := &stubAliasRepo{
			targets: map[string][]domain.AliasTarget{
				"chat-test": {{Alias: "chat-test", Position: 1, Provider: "flaky", Model: "m1"}},
			},
		}
		uc := NewChatUsecase(aliases, tenantRepo, &memUsageRepo{}, nil, nil, nil, nil, map[string]domain.LLMClient{
			"flaky": flaky,
		}, ChatConfig{MaxAttempts: 3, RetryBaseDelay: time.Millisecond})

		resp, err := uc.Chat(context.Background(), auth, "req_retry", domain.ChatRequest{
			Model:    "chat-test",
			Messages: []domain.Message{{Role: "user", Content: "hello"}},
		})
		require.NoError(t, err)
		require.Equal(t, 3, flaky.Calls())
		require.Contains(t, resp.Content, "recovered response")
	})

	t.Run("permanent error never retries and never falls back", func(t *testing.T) {
		perm := infrastructure.NewFlakyClient(infrastructure.FlakyConfig{
			AlwaysFail: true,
			FailErr:    domain.NewPermanentError(400, "invalid prompt", nil),
		})
		backup := infrastructure.NewFakeClient()
		aliases := &stubAliasRepo{
			targets: map[string][]domain.AliasTarget{
				"chat-test": {
					{Alias: "chat-test", Position: 1, Provider: "perm", Model: "m1"},
					{Alias: "chat-test", Position: 2, Provider: "backup", Model: "fake"},
				},
			},
		}
		uc := NewChatUsecase(aliases, tenantRepo, &memUsageRepo{}, nil, nil, nil, nil, map[string]domain.LLMClient{
			"perm":   perm,
			"backup": backup,
		}, ChatConfig{MaxAttempts: 3, RetryBaseDelay: time.Millisecond})

		_, err := uc.Chat(context.Background(), auth, "req_perm", domain.ChatRequest{
			Model:    "chat-test",
			Messages: []domain.Message{{Role: "user", Content: "hello"}},
		})
		require.ErrorIs(t, err, domain.ErrInvalidInput)
		require.Equal(t, 1, perm.Calls())
	})

	t.Run("falls back when primary exhausted, opens breaker, skips open primary, and recovers", func(t *testing.T) {
		var logBuf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

		// Fails first 4 calls (2 requests x 2 attempts = 4), then succeeds on trial recovery!
		primary := infrastructure.NewFlakyClient(infrastructure.FlakyConfig{
			FailFirstN: 4,
			FailErr:    domain.NewRetryableError(503, "primary down", nil),
		})
		fallback := infrastructure.NewFakeClient()
		aliases := &stubAliasRepo{
			targets: map[string][]domain.AliasTarget{
				"chat-default": {
					{Alias: "chat-default", Position: 1, Provider: "primary", Model: "m-primary"},
					{Alias: "chat-default", Position: 2, Provider: "fallback", Model: "m-fallback"},
				},
			},
		}
		breakers := infrastructure.NewBreakerRegistry(2, 40*time.Millisecond, logger)
		usageRepo := &memUsageRepo{}

		uc := NewChatUsecase(aliases, tenantRepo, usageRepo, nil, breakers, nil, nil, map[string]domain.LLMClient{
			"primary":  primary,
			"fallback": fallback,
		}, ChatConfig{MaxAttempts: 2, RetryBaseDelay: time.Millisecond})

		// Request 1 & 2: primary fails 2x each -> fallback succeeds, breaker opens after 2nd failure.
		for i := 0; i < 2; i++ {
			resp, err := uc.Chat(context.Background(), auth, "req_fb", domain.ChatRequest{
				Model:    "chat-default",
				Messages: []domain.Message{{Role: "user", Content: "hello"}},
			})
			require.NoError(t, err)
			require.Equal(t, "fallback", resp.Provider)
		}
		require.Equal(t, 4, primary.Calls())
		require.Equal(t, "open", breakers.State("primary:m-primary"))

		// Request 3 while breaker is open: skips primary without calling Complete!
		resp3, err := uc.Chat(context.Background(), auth, "req_open", domain.ChatRequest{
			Model:    "chat-default",
			Messages: []domain.Message{{Role: "user", Content: "hello"}},
		})
		require.NoError(t, err)
		require.Equal(t, "fallback", resp3.Provider)
		require.Equal(t, 4, primary.Calls())

		// Wait for cooldown -> half-open trial succeeds and closes breaker.
		time.Sleep(50 * time.Millisecond)
		resp4, err := uc.Chat(context.Background(), auth, "req_rec", domain.ChatRequest{
			Model:    "chat-default",
			Messages: []domain.Message{{Role: "user", Content: "hello"}},
		})
		require.NoError(t, err)
		require.Equal(t, "primary", resp4.Provider)
		require.Equal(t, "closed", breakers.State("primary:m-primary"))
		require.Contains(t, logBuf.String(), "circuit breaker state changed")
	})

	t.Run("all targets failing returns UpstreamUnavailableError", func(t *testing.T) {
		down := infrastructure.NewFlakyClient(infrastructure.FlakyConfig{AlwaysFail: true})
		aliases := &stubAliasRepo{
			targets: map[string][]domain.AliasTarget{
				"chat-default": {{Alias: "chat-default", Position: 1, Provider: "down", Model: "m1"}},
			},
		}
		uc := NewChatUsecase(aliases, tenantRepo, &memUsageRepo{}, nil, nil, nil, nil, map[string]domain.LLMClient{
			"down": down,
		}, ChatConfig{MaxAttempts: 2, RetryBaseDelay: time.Millisecond})

		_, err := uc.Chat(context.Background(), auth, "req_all_down", domain.ChatRequest{
			Model:    "chat-default",
			Messages: []domain.Message{{Role: "user", Content: "hello"}},
		})
		var upErr *domain.UpstreamUnavailableError
		require.ErrorAs(t, err, &upErr)
		require.Greater(t, upErr.RetryAfterSeconds, 0)
	})

	t.Run("request timeout cancels slow provider", func(t *testing.T) {
		slow := infrastructure.NewFlakyClient(infrastructure.FlakyConfig{Delay: 200 * time.Millisecond})
		aliases := &stubAliasRepo{
			targets: map[string][]domain.AliasTarget{
				"chat-slow": {{Alias: "chat-slow", Position: 1, Provider: "slow", Model: "m1"}},
			},
		}
		uc := NewChatUsecase(aliases, tenantRepo, &memUsageRepo{}, nil, nil, nil, nil, map[string]domain.LLMClient{
			"slow": slow,
		}, ChatConfig{MaxAttempts: 2, RetryBaseDelay: time.Millisecond, RequestTimeout: 30 * time.Millisecond})

		start := time.Now()
		_, err := uc.Chat(context.Background(), auth, "req_timeout", domain.ChatRequest{
			Model:    "chat-slow",
			Messages: []domain.Message{{Role: "user", Content: "hello"}},
		})
		require.ErrorIs(t, err, domain.ErrUpstreamUnavailable)
		require.Less(t, time.Since(start), 150*time.Millisecond)
	})
}
