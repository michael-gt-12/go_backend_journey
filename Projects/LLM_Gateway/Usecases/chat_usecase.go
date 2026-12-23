package usecases

import (
	"context"
	"fmt"
	"strings"

	domain "llmgateway/Domain"
)

const defaultMaxTokens = 512

// ChatConfig holds request limits for ChatUsecase.
type ChatConfig struct {
	MaxOutputTokens int
}

type chatUsecase struct {
	aliases domain.AliasRepository
	clients map[string]domain.LLMClient
	cfg     ChatConfig
}

// NewChatUsecase constructs a domain.ChatUsecase routing aliases to configured providers.
func NewChatUsecase(aliases domain.AliasRepository, clients map[string]domain.LLMClient, cfg ChatConfig) domain.ChatUsecase {
	if cfg.MaxOutputTokens <= 0 {
		cfg.MaxOutputTokens = 1024
	}
	return &chatUsecase{
		aliases: aliases,
		clients: clients,
		cfg:     cfg,
	}
}

func (u *chatUsecase) Chat(ctx context.Context, _ domain.AuthContext, requestID string, req domain.ChatRequest) (domain.ChatResponse, error) {
	alias := strings.TrimSpace(req.Model)
	if alias == "" {
		return domain.ChatResponse{}, fmt.Errorf("%w: model alias is required", domain.ErrUnknownAlias)
	}

	temp, maxTokens, err := u.validateRequest(req)
	if err != nil {
		return domain.ChatResponse{}, err
	}

	targets, err := u.aliases.GetTargetsByAlias(ctx, alias)
	if err != nil {
		return domain.ChatResponse{}, fmt.Errorf("resolve alias: %w", err)
	}
	if len(targets) == 0 {
		return domain.ChatResponse{}, fmt.Errorf("%w: %s", domain.ErrUnknownAlias, alias)
	}

	// Day 53 routes to the first target in the alias.
	target := targets[0]
	client, ok := u.clients[target.Provider]
	if !ok {
		return domain.ChatResponse{}, fmt.Errorf("%w: provider %s is not configured", domain.ErrUpstreamUnavailable, target.Provider)
	}

	resp, err := client.Complete(ctx, domain.Request{
		Model:       target.Model,
		Messages:    req.Messages,
		Temperature: temp,
		MaxTokens:   maxTokens,
	})
	if err != nil {
		if domain.IsPermanent(err) {
			return domain.ChatResponse{}, fmt.Errorf("%w: %s", domain.ErrInvalidInput, err.Error())
		}
		return domain.ChatResponse{}, fmt.Errorf("%w: %s", domain.ErrUpstreamUnavailable, err.Error())
	}

	modelUsed := resp.Model
	if modelUsed == "" {
		modelUsed = target.Model
	}

	return domain.ChatResponse{
		ID:       requestID,
		Content:  resp.Content,
		Model:    modelUsed,
		Provider: target.Provider,
		Usage: domain.UsageSummary{
			InputTokens:  resp.InputTokens,
			OutputTokens: resp.OutputTokens,
		},
		Cached: false,
	}, nil
}

func (u *chatUsecase) validateRequest(req domain.ChatRequest) (float64, int, error) {
	if len(req.Messages) == 0 {
		return 0, 0, fmt.Errorf("%w: messages cannot be empty", domain.ErrInvalidInput)
	}
	hasUser := false
	for _, m := range req.Messages {
		switch m.Role {
		case "system", "assistant":
		case "user":
			if strings.TrimSpace(m.Content) != "" {
				hasUser = true
			}
		default:
			return 0, 0, fmt.Errorf("%w: invalid role %q", domain.ErrInvalidInput, m.Role)
		}
	}
	if !hasUser {
		return 0, 0, fmt.Errorf("%w: at least one non-empty user message is required", domain.ErrInvalidInput)
	}

	temp := 0.0
	if req.Temperature != nil {
		if *req.Temperature < 0 || *req.Temperature > 2 {
			return 0, 0, fmt.Errorf("%w: temperature must be between 0 and 2", domain.ErrInvalidInput)
		}
		temp = *req.Temperature
	}

	maxTokens := defaultMaxTokens
	if maxTokens > u.cfg.MaxOutputTokens {
		maxTokens = u.cfg.MaxOutputTokens
	}
	if req.MaxTokens != nil {
		if *req.MaxTokens <= 0 || *req.MaxTokens > u.cfg.MaxOutputTokens {
			return 0, 0, fmt.Errorf("%w: max_tokens must be between 1 and %d", domain.ErrInvalidInput, u.cfg.MaxOutputTokens)
		}
		maxTokens = *req.MaxTokens
	}

	return temp, maxTokens, nil
}
