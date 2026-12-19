package domain

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrRateLimited indicates the LLM provider returned HTTP 429 / quota exceeded.
var ErrRateLimited = errors.New("llm provider rate limited")

// RateLimitError wraps ErrRateLimited with an optional Retry-After duration (FR-55).
type RateLimitError struct {
	RetryAfter time.Duration
	Message    string
}

func (e *RateLimitError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s: %s", ErrRateLimited, e.Message)
	}
	return ErrRateLimited.Error()
}

func (e *RateLimitError) Unwrap() error {
	return ErrRateLimited
}

// Request represents a prompt sent to an LLM provider.
type Request struct {
	System      string
	Prompt      string
	Temperature float64
}

// Response represents the raw completion returned by an LLM provider.
type Response struct {
	Content string
	Model   string
}

// LLMClient abstracts LLM text generation and streaming across Fake and Gemini providers (FR-53).
type LLMClient interface {
	Complete(ctx context.Context, req Request) (Response, error)
	Stream(ctx context.Context, req Request, onToken func(token string) error) error
}
