package usecases

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	domain "llmgateway/Domain"
)

const (
	defaultMaxTokens      = 512
	defaultMaxAttempts    = 3
	defaultRetryBaseDelay = 100 * time.Millisecond
	defaultRequestTimeout = 60 * time.Second
)

// ChatConfig holds request limits, retry, and timeout settings for ChatUsecase.
type ChatConfig struct {
	MaxOutputTokens int
	MaxAttempts     int
	RetryBaseDelay  time.Duration
	RequestTimeout  time.Duration
}

type chatUsecase struct {
	aliases  domain.AliasRepository
	tenants  domain.TenantRepository
	usage    domain.UsageRepository
	limiter  domain.RateLimiter
	breakers domain.CircuitBreakerRegistry
	clients  map[string]domain.LLMClient
	cfg      ChatConfig
}

// NewChatUsecase constructs a domain.ChatUsecase with rate limiting, quota, retries, fallback, and circuit breaking.
func NewChatUsecase(
	aliases domain.AliasRepository,
	tenants domain.TenantRepository,
	usage domain.UsageRepository,
	limiter domain.RateLimiter,
	breakers domain.CircuitBreakerRegistry,
	clients map[string]domain.LLMClient,
	cfg ChatConfig,
) domain.ChatUsecase {
	if cfg.MaxOutputTokens <= 0 {
		cfg.MaxOutputTokens = 1024
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = defaultMaxAttempts
	}
	if cfg.RetryBaseDelay <= 0 {
		cfg.RetryBaseDelay = defaultRetryBaseDelay
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = defaultRequestTimeout
	}
	return &chatUsecase{
		aliases:  aliases,
		tenants:  tenants,
		usage:    usage,
		limiter:  limiter,
		breakers: breakers,
		clients:  clients,
		cfg:      cfg,
	}
}

func (u *chatUsecase) Chat(ctx context.Context, auth domain.AuthContext, requestID string, req domain.ChatRequest) (domain.ChatResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, u.cfg.RequestTimeout)
	defer cancel()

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
				Provider:  targets[0].Provider,
				Model:     targets[0].Model,
				LatencyMS: int(time.Since(start).Milliseconds()),
				Status:    "quota_exceeded",
			})
			return domain.ChatResponse{}, domain.ErrQuotaExceeded
		}
	}

	// 4. Route through ordered targets with circuit breaker, retries, and fallback (FR-25 to FR-29).
	var lastErr error
	var lastTarget domain.AliasTarget

	for _, target := range targets {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			lastTarget = target
			break
		}

		lastTarget = target
		targetKey := target.Provider + ":" + target.Model

		if u.breakers != nil && !u.breakers.Allow(targetKey) {
			lastErr = fmt.Errorf("circuit breaker open for %s", targetKey)
			continue
		}

		client, ok := u.clients[target.Provider]
		if !ok {
			if u.breakers != nil {
				u.breakers.RecordFailure(targetKey)
			}
			lastErr = fmt.Errorf("provider %s is not configured", target.Provider)
			continue
		}

		resp, permanent, callErr := u.callWithRetries(ctx, client, domain.Request{
			Model:       target.Model,
			Messages:    req.Messages,
			Temperature: temp,
			MaxTokens:   maxTokens,
		})
		if callErr == nil {
			if u.breakers != nil {
				u.breakers.RecordSuccess(targetKey)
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

		if permanent {
			// Permanent 4xx request error: never retry and never fall back (FR-25, FR-26).
			u.recordEvent(ctx, domain.UsageEvent{
				RequestID: requestID,
				TenantID:  auth.TenantID,
				KeyID:     auth.KeyID,
				Alias:     alias,
				Provider:  target.Provider,
				Model:     target.Model,
				LatencyMS: int(time.Since(start).Milliseconds()),
				Status:    "rejected",
			})
			return domain.ChatResponse{}, fmt.Errorf("%w: %s", domain.ErrInvalidInput, callErr.Error())
		}

		if u.breakers != nil {
			u.breakers.RecordFailure(targetKey)
		}
		lastErr = callErr
	}

	u.recordEvent(ctx, domain.UsageEvent{
		RequestID: requestID,
		TenantID:  auth.TenantID,
		KeyID:     auth.KeyID,
		Alias:     alias,
		Provider:  lastTarget.Provider,
		Model:     lastTarget.Model,
		LatencyMS: int(time.Since(start).Milliseconds()),
		Status:    "failed",
	})
	msg := "all upstream targets failed"
	if lastErr != nil {
		msg = fmt.Sprintf("all upstream targets failed: %v", lastErr)
	}
	return domain.ChatResponse{}, &domain.UpstreamUnavailableError{
		RetryAfterSeconds: 30,
		Message:           msg,
	}
}

func (u *chatUsecase) callWithRetries(ctx context.Context, client domain.LLMClient, req domain.Request) (domain.Response, bool, error) {
	var lastErr error
	for attempt := 1; attempt <= u.cfg.MaxAttempts; attempt++ {
		if ctx.Err() != nil {
			return domain.Response{}, false, ctx.Err()
		}

		resp, err := client.Complete(ctx, req)
		if err == nil {
			return resp, false, nil
		}
		if domain.IsPermanent(err) {
			return domain.Response{}, true, err
		}
		lastErr = err

		if attempt < u.cfg.MaxAttempts {
			wait := backoffWithJitter(u.cfg.RetryBaseDelay, attempt)
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return domain.Response{}, false, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return domain.Response{}, false, lastErr
}

func backoffWithJitter(base time.Duration, attempt int) time.Duration {
	exp := base * time.Duration(1<<(attempt-1))
	if exp <= 0 {
		return base
	}
	jitter := time.Duration(rand.Int64N(int64(exp/2 + 1)))
	return exp + jitter
}

func (u *chatUsecase) recordEvent(ctx context.Context, event domain.UsageEvent) {
	if u.usage == nil {
		return
	}
	// Use WithoutCancel so request timeout/cancellation doesn't drop the metering row.
	_ = u.usage.RecordUsageEvent(context.WithoutCancel(ctx), event)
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
