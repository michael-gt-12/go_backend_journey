package usecases

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	domain "llmgateway/Domain"
)

const (
	defaultMaxTokens         = 512
	defaultMaxPromptChars    = 20000
	defaultMaxRequestCostUSD = 0.05
	defaultMaxAttempts       = 3
	defaultRetryBaseDelay    = 100 * time.Millisecond
	defaultRequestTimeout    = 60 * time.Second
)

// ChatConfig holds request limits, caching, retry, and timeout settings for ChatUsecase.
type ChatConfig struct {
	MaxOutputTokens   int
	MaxPromptChars    int
	MaxRequestCostUSD float64
	MaxAttempts       int
	RetryBaseDelay    time.Duration
	RequestTimeout    time.Duration
}

type chatUsecase struct {
	aliases  domain.AliasRepository
	tenants  domain.TenantRepository
	usage    domain.UsageRepository
	limiter  domain.RateLimiter
	breakers domain.CircuitBreakerRegistry
	cache    domain.ResponseCache
	metrics  domain.MetricsRecorder
	clients  map[string]domain.LLMClient
	cfg      ChatConfig
}

// NewChatUsecase constructs a domain.ChatUsecase with rate limiting, ceilings, caching, quota, retries, fallback, and circuit breaking.
func NewChatUsecase(
	aliases domain.AliasRepository,
	tenants domain.TenantRepository,
	usage domain.UsageRepository,
	limiter domain.RateLimiter,
	breakers domain.CircuitBreakerRegistry,
	cache domain.ResponseCache,
	metrics domain.MetricsRecorder,
	clients map[string]domain.LLMClient,
	cfg ChatConfig,
) domain.ChatUsecase {
	if cfg.MaxOutputTokens <= 0 {
		cfg.MaxOutputTokens = 1024
	}
	if cfg.MaxPromptChars <= 0 {
		cfg.MaxPromptChars = defaultMaxPromptChars
	}
	if cfg.MaxRequestCostUSD <= 0 {
		cfg.MaxRequestCostUSD = defaultMaxRequestCostUSD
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
		cache:    cache,
		metrics:  metrics,
		clients:  clients,
		cfg:      cfg,
	}
}

func (u *chatUsecase) Chat(ctx context.Context, auth domain.AuthContext, requestID string, req domain.ChatRequest) (domain.ChatResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, u.cfg.RequestTimeout)
	defer cancel()

	start := time.Now()
	alias := strings.TrimSpace(req.Model)

	// 1. Per-key rate limit (FR-17, FR-18, FR-34: cache hits also count against rate limit).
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

	// 2. Request validation (FR-7 to FR-10).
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

	temp, maxTokens, totalRunes, err := u.validateRequest(req)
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

	// 3. Worst-case cost ceiling check (FR-11).
	if worstCaseUSD := estimateWorstCaseCostUSD(totalRunes, maxTokens, targets); worstCaseUSD > u.cfg.MaxRequestCostUSD {
		u.recordEvent(ctx, domain.UsageEvent{
			RequestID: requestID,
			TenantID:  auth.TenantID,
			KeyID:     auth.KeyID,
			Alias:     alias,
			Provider:  targets[0].Provider,
			Model:     targets[0].Model,
			LatencyMS: int(time.Since(start).Milliseconds()),
			Status:    "rejected",
		})
		return domain.ChatResponse{}, fmt.Errorf("%w: worst-case $%.4f exceeds $%.4f", domain.ErrCostExceeded, worstCaseUSD, u.cfg.MaxRequestCostUSD)
	}

	// Load tenant for cache TTL and monthly quota.
	var tenant domain.Tenant
	if u.tenants != nil {
		tenant, err = u.tenants.GetTenantByID(ctx, auth.TenantID)
		if err != nil {
			return domain.ChatResponse{}, fmt.Errorf("load tenant: %w", err)
		}
	}

	// 4. Deterministic cache lookup (FR-31 to FR-34: temperature == 0 and tenant TTL > 0).
	cacheEligible := u.cache != nil && temp == 0 && tenant.CacheTTLSeconds > 0
	var cacheKey string
	if cacheEligible {
		cacheKey = buildCacheKey(auth.TenantID, alias, req.Messages, temp, maxTokens)
		if cachedResp, hit := u.cache.Get(ctx, requestID, cacheKey); hit {
			cachedResp.ID = requestID
			cachedResp.Cached = true
			u.recordEvent(ctx, domain.UsageEvent{
				RequestID:    requestID,
				TenantID:     auth.TenantID,
				KeyID:        auth.KeyID,
				Alias:        alias,
				Provider:     cachedResp.Provider,
				Model:        cachedResp.Model,
				InputTokens:  0,
				OutputTokens: 0,
				CostMicroUSD: 0,
				LatencyMS:    int(time.Since(start).Milliseconds()),
				Status:       "cache_hit",
				CacheHit:     true,
			})
			return cachedResp, nil
		}
	}

	// 5. Monthly token quota check (FR-19).
	if u.tenants != nil && u.usage != nil {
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

	// 6. Route through ordered targets with circuit breaker, retries, and fallback (FR-25 to FR-29).
	var lastErr error
	var lastTarget domain.AliasTarget

	for idx, target := range targets {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			lastTarget = target
			break
		}

		if idx > 0 && u.metrics != nil {
			prevTarget := targets[idx-1]
			u.metrics.IncFallback(alias, prevTarget.Provider+":"+prevTarget.Model, target.Provider+":"+target.Model)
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

			chatResp := domain.ChatResponse{
				ID:       requestID,
				Content:  resp.Content,
				Model:    modelUsed,
				Provider: target.Provider,
				Usage: domain.UsageSummary{
					InputTokens:  resp.InputTokens,
					OutputTokens: resp.OutputTokens,
				},
				Cached: false,
			}
			if cacheEligible {
				u.cache.Set(ctx, requestID, cacheKey, chatResp, time.Duration(tenant.CacheTTLSeconds)*time.Second)
			}
			return chatResp, nil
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

func buildCacheKey(tenantID, alias string, messages []domain.Message, temp float64, maxTokens int) string {
	var b strings.Builder
	b.WriteString(alias)
	b.WriteByte(0)
	b.WriteString(strconv.FormatFloat(temp, 'f', -1, 64))
	b.WriteByte(0)
	b.WriteString(strconv.Itoa(maxTokens))
	for _, m := range messages {
		b.WriteByte(0)
		b.WriteString(m.Role)
		b.WriteByte(1)
		b.WriteString(normalizeMessageContent(m.Content))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return fmt.Sprintf("cache:%s:%s", tenantID, hex.EncodeToString(sum[:]))
}

func normalizeMessageContent(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(s)
}

func estimateWorstCaseCostUSD(totalRunes, maxTokens int, targets []domain.AliasTarget) float64 {
	estInputTokens := (totalRunes + 3) / 4
	if estInputTokens < 1 {
		estInputTokens = 1
	}
	maxCost := 0.0
	for _, t := range targets {
		costUSD := (float64(estInputTokens)*t.InputPricePerMTok + float64(maxTokens)*t.OutputPricePerMTok) / 1_000_000.0
		if costUSD > maxCost {
			maxCost = costUSD
		}
	}
	return maxCost
}

func (u *chatUsecase) recordEvent(ctx context.Context, event domain.UsageEvent) {
	if u.metrics != nil {
		modelLabel := event.Model
		if modelLabel == "" {
			modelLabel = event.Alias
		}
		u.metrics.ObserveRequest(event.TenantID, modelLabel, event.Status, float64(event.LatencyMS)/1000.0)
		if event.CacheHit {
			u.metrics.IncCacheHit(event.TenantID, modelLabel)
		} else if event.Status == "success" {
			u.metrics.AddTokens(event.TenantID, modelLabel, event.InputTokens, event.OutputTokens)
		}
	}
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

func (u *chatUsecase) validateRequest(req domain.ChatRequest) (float64, int, int, error) {
	if len(req.Messages) == 0 {
		return 0, 0, 0, fmt.Errorf("%w: messages cannot be empty", domain.ErrInvalidInput)
	}
	hasUser := false
	totalRunes := 0
	for _, m := range req.Messages {
		totalRunes += utf8.RuneCountInString(m.Content)
		switch m.Role {
		case "system", "assistant":
		case "user":
			if strings.TrimSpace(m.Content) != "" {
				hasUser = true
			}
		default:
			return 0, 0, 0, fmt.Errorf("%w: invalid role %q", domain.ErrInvalidInput, m.Role)
		}
	}
	if !hasUser {
		return 0, 0, 0, fmt.Errorf("%w: at least one non-empty user message is required", domain.ErrInvalidInput)
	}
	if totalRunes > u.cfg.MaxPromptChars {
		return 0, 0, 0, fmt.Errorf("%w: prompt is %d runes, max is %d", domain.ErrPromptTooLarge, totalRunes, u.cfg.MaxPromptChars)
	}

	temp := 0.0
	if req.Temperature != nil {
		if *req.Temperature < 0 || *req.Temperature > 2 {
			return 0, 0, 0, fmt.Errorf("%w: temperature must be between 0 and 2", domain.ErrInvalidInput)
		}
		temp = *req.Temperature
	}

	maxTokens := defaultMaxTokens
	if maxTokens > u.cfg.MaxOutputTokens {
		maxTokens = u.cfg.MaxOutputTokens
	}
	if req.MaxTokens != nil {
		if *req.MaxTokens <= 0 || *req.MaxTokens > u.cfg.MaxOutputTokens {
			return 0, 0, 0, fmt.Errorf("%w: max_tokens must be between 1 and %d", domain.ErrInvalidInput, u.cfg.MaxOutputTokens)
		}
		maxTokens = *req.MaxTokens
	}

	return temp, maxTokens, totalRunes, nil
}
