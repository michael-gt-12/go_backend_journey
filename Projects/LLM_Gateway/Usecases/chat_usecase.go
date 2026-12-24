package usecases

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	domain "llmgateway/Domain"
)

const defaultMaxTokens = 512

// ChatConfig holds request limits for ChatUsecase.
type ChatConfig struct {
	MaxOutputTokens int
}

type chatUsecase struct {
	aliases domain.AliasRepository
	tenants domain.TenantRepository
	usage   domain.UsageRepository
	limiter domain.RateLimiter
	clients map[string]domain.LLMClient
	cfg     ChatConfig
}

// NewChatUsecase constructs a domain.ChatUsecase with rate limiting, quota checks, and usage metering.
func NewChatUsecase(
	aliases domain.AliasRepository,
	tenants domain.TenantRepository,
	usage domain.UsageRepository,
	limiter domain.RateLimiter,
	clients map[string]domain.LLMClient,
	cfg ChatConfig,
) domain.ChatUsecase {
	if cfg.MaxOutputTokens <= 0 {
		cfg.MaxOutputTokens = 1024
	}
	return &chatUsecase{
		aliases: aliases,
		tenants: tenants,
		usage:   usage,
		limiter: limiter,
		clients: clients,
		cfg:     cfg,
	}
}

func (u *chatUsecase) Chat(ctx context.Context, auth domain.AuthContext, requestID string, req domain.ChatRequest) (domain.ChatResponse, error) {
	start := time.Now()
	alias := strings.TrimSpace(req.Model)

	// 1. Per-key rate limit (FR-17, FR-18).
	if u.limiter != nil {
		allowed, retryAfter := u.limiter.Allow(ctx, requestID, auth.KeyID)
		if !allowed {
			u.recordEvent(ctx, domain.UsageEvent{
				RequestID: requestID,
				TenantID:  auth.TenantID,
				KeyID:     auth.KeyID,
				Alias:     alias,
				LatencyMS: int(time.Since(start).Milliseconds()),
				Status:    "rate_limited",
			})
			return domain.ChatResponse{}, &domain.RateLimitError{RetryAfterSeconds: retryAfter}
		}
	}

	// 2. Request validation (FR-7 to FR-9).
	if alias == "" {
		u.recordEvent(ctx, domain.UsageEvent{
			RequestID: requestID,
			TenantID:  auth.TenantID,
			KeyID:     auth.KeyID,
			Alias:     alias,
			LatencyMS: int(time.Since(start).Milliseconds()),
			Status:    "rejected",
		})
		return domain.ChatResponse{}, fmt.Errorf("%w: model alias is required", domain.ErrUnknownAlias)
	}

	temp, maxTokens, err := u.validateRequest(req)
	if err != nil {
		u.recordEvent(ctx, domain.UsageEvent{
			RequestID: requestID,
			TenantID:  auth.TenantID,
			KeyID:     auth.KeyID,
			Alias:     alias,
			LatencyMS: int(time.Since(start).Milliseconds()),
			Status:    "rejected",
		})
		return domain.ChatResponse{}, err
	}

	targets, err := u.aliases.GetTargetsByAlias(ctx, alias)
	if err != nil {
		return domain.ChatResponse{}, fmt.Errorf("resolve alias: %w", err)
	}
	if len(targets) == 0 {
		u.recordEvent(ctx, domain.UsageEvent{
			RequestID: requestID,
			TenantID:  auth.TenantID,
			KeyID:     auth.KeyID,
			Alias:     alias,
			LatencyMS: int(time.Since(start).Milliseconds()),
			Status:    "rejected",
		})
		return domain.ChatResponse{}, fmt.Errorf("%w: %s", domain.ErrUnknownAlias, alias)
	}

	target := targets[0]

	// 3. Monthly token quota check (FR-19).
	if u.tenants != nil && u.usage != nil {
		tenant, err := u.tenants.GetTenantByID(ctx, auth.TenantID)
		if err != nil {
			return domain.ChatResponse{}, fmt.Errorf("load tenant quota: %w", err)
		}
		usedTokens, err := u.usage.GetTenantMonthlyTokens(ctx, auth.TenantID, utcMonthStart(time.Now()))
		if err != nil {
			return domain.ChatResponse{}, fmt.Errorf("check monthly quota: %w", err)
		}
		if usedTokens >= tenant.MonthlyTokenQuota {
			u.recordEvent(ctx, domain.UsageEvent{
				RequestID: requestID,
				TenantID:  auth.TenantID,
				KeyID:     auth.KeyID,
				Alias:     alias,
				Provider:  target.Provider,
				Model:     target.Model,
				LatencyMS: int(time.Since(start).Milliseconds()),
				Status:    "quota_exceeded",
			})
			return domain.ChatResponse{}, domain.ErrQuotaExceeded
		}
	}

	// 4. Call provider.
	client, ok := u.clients[target.Provider]
	if !ok {
		u.recordEvent(ctx, domain.UsageEvent{
			RequestID: requestID,
			TenantID:  auth.TenantID,
			KeyID:     auth.KeyID,
			Alias:     alias,
			Provider:  target.Provider,
			Model:     target.Model,
			LatencyMS: int(time.Since(start).Milliseconds()),
			Status:    "failed",
		})
		return domain.ChatResponse{}, fmt.Errorf("%w: provider %s is not configured", domain.ErrUpstreamUnavailable, target.Provider)
	}

	resp, err := client.Complete(ctx, domain.Request{
		Model:       target.Model,
		Messages:    req.Messages,
		Temperature: temp,
		MaxTokens:   maxTokens,
	})
	if err != nil {
		status := "failed"
		mappedErr := fmt.Errorf("%w: %s", domain.ErrUpstreamUnavailable, err.Error())
		if domain.IsPermanent(err) {
			status = "rejected"
			mappedErr = fmt.Errorf("%w: %s", domain.ErrInvalidInput, err.Error())
		}
		u.recordEvent(ctx, domain.UsageEvent{
			RequestID: requestID,
			TenantID:  auth.TenantID,
			KeyID:     auth.KeyID,
			Alias:     alias,
			Provider:  target.Provider,
			Model:     target.Model,
			LatencyMS: int(time.Since(start).Milliseconds()),
			Status:    status,
		})
		return domain.ChatResponse{}, mappedErr
	}

	modelUsed := resp.Model
	if modelUsed == "" {
		modelUsed = target.Model
	}

	costMicroUSD := computeCostMicroUSD(resp.InputTokens, resp.OutputTokens, target)
	u.recordEvent(ctx, domain.UsageEvent{
		RequestID:    requestID,
		TenantID:     auth.TenantID,
		KeyID:        auth.KeyID,
		Alias:        alias,
		Provider:     target.Provider,
		Model:        modelUsed,
		InputTokens:  resp.InputTokens,
		OutputTokens: resp.OutputTokens,
		CostMicroUSD: costMicroUSD,
		LatencyMS:    int(time.Since(start).Milliseconds()),
		Status:       "success",
		CacheHit:     false,
	})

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

func (u *chatUsecase) recordEvent(ctx context.Context, event domain.UsageEvent) {
	if u.usage == nil {
		return
	}
	_ = u.usage.RecordUsageEvent(ctx, event)
}

func computeCostMicroUSD(inputTokens, outputTokens int, target domain.AliasTarget) int64 {
	// price_per_mtok is USD per 1,000,000 tokens, which equals micro-USD per token.
	cost := float64(inputTokens)*target.InputPricePerMTok + float64(outputTokens)*target.OutputPricePerMTok
	return int64(math.Round(cost))
}

func utcMonthStart(t time.Time) time.Time {
	utc := t.UTC()
	return time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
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
