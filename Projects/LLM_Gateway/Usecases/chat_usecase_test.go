package usecases

import (
	"context"
	"testing"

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

func TestChatUsecase_RoutingAndValidation(t *testing.T) {
	aliases := &stubAliasRepo{
		targets: map[string][]domain.AliasTarget{
			"chat-fake": {{Alias: "chat-fake", Position: 1, Provider: "fake", Model: "fake"}},
			"chat-perm": {{Alias: "chat-perm", Position: 1, Provider: "perm", Model: "bad"}},
			"chat-down": {{Alias: "chat-down", Position: 1, Provider: "down", Model: "slow"}},
		},
	}
	clients := map[string]domain.LLMClient{
		"fake": infrastructure.NewFakeClient(),
		"perm": &stubErrClient{err: domain.NewPermanentError(400, "bad prompt", nil)},
		"down": &stubErrClient{err: domain.NewRetryableError(503, "provider overloaded", nil)},
	}
	uc := NewChatUsecase(aliases, clients, ChatConfig{MaxOutputTokens: 1024})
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
}
