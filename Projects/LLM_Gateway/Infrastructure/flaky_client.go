package infrastructure

import (
	"context"
	"fmt"
	"sync"
	"time"

	domain "llmgateway/Domain"
)

// FlakyClient is a controllable test double that can fail N times or delay before succeeding.
type FlakyClient struct {
	mu           sync.Mutex
	calls        int
	failFirstN   int
	alwaysFail   bool
	failErr      error
	delay        time.Duration
	responseText string
}

// FlakyConfig configures FlakyClient behaviour.
type FlakyConfig struct {
	FailFirstN   int
	AlwaysFail   bool
	FailErr      error
	Delay        time.Duration
	ResponseText string
}

// NewFlakyClient creates a FlakyClient.
func NewFlakyClient(cfg FlakyConfig) *FlakyClient {
	if cfg.FailErr == nil {
		cfg.FailErr = domain.NewRetryableError(503, "flaky upstream error", nil)
	}
	return &FlakyClient{
		failFirstN:   cfg.FailFirstN,
		alwaysFail:   cfg.AlwaysFail,
		failErr:      cfg.FailErr,
		delay:        cfg.Delay,
		responseText: cfg.ResponseText,
	}
}

// Complete optionally delays, then fails or succeeds based on configuration.
func (c *FlakyClient) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	if c.delay > 0 {
		timer := time.NewTimer(c.delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return domain.Response{}, domain.NewRetryableError(0, "flaky client cancelled", ctx.Err())
		case <-timer.C:
		}
	}

	c.mu.Lock()
	c.calls++
	callNum := c.calls
	shouldFail := c.alwaysFail || callNum <= c.failFirstN
	c.mu.Unlock()

	if shouldFail {
		return domain.Response{}, c.failErr
	}

	text := c.responseText
	if text == "" {
		text = fmt.Sprintf("recovered response (%s)", req.Model)
	}
	return domain.Response{
		Content:      text,
		Model:        req.Model,
		InputTokens:  5,
		OutputTokens: 7,
	}, nil
}

// Calls returns how many times Complete was invoked.
func (c *FlakyClient) Calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}
