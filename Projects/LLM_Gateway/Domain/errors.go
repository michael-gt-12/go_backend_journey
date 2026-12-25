package domain

import (
	"errors"
	"fmt"
)

var (
	ErrTenantConflict      = errors.New("tenant already exists")
	ErrNotFound            = errors.New("resource not found")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrInvalidInput        = errors.New("invalid input")
	ErrUnknownAlias        = errors.New("unknown model alias")
	ErrPromptTooLarge      = errors.New("prompt exceeds maximum length")
	ErrCostExceeded        = errors.New("estimated request cost exceeds maximum")
	ErrUpstreamUnavailable = errors.New("upstream provider unavailable")
	ErrQuotaExceeded       = errors.New("monthly token quota exceeded")
)

// RateLimitError indicates the API key exceeded its per-minute request limit.
type RateLimitError struct {
	RetryAfterSeconds int
}

func (e *RateLimitError) Error() string {
	return "rate limit exceeded"
}

// UpstreamUnavailableError indicates all targets failed or had open breakers.
type UpstreamUnavailableError struct {
	RetryAfterSeconds int
	Message           string
}

func (e *UpstreamUnavailableError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return ErrUpstreamUnavailable.Error()
}

func (e *UpstreamUnavailableError) Unwrap() error {
	return ErrUpstreamUnavailable
}

// ProviderError distinguishes retryable upstream failures (timeout, 429, 5xx)
// from permanent client/request errors (other 4xx).
type ProviderError struct {
	Retryable  bool
	StatusCode int
	Message    string
	Err        error
}

func (e *ProviderError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

func (e *ProviderError) Unwrap() error {
	return e.Err
}

// NewRetryableError creates a retryable ProviderError.
func NewRetryableError(statusCode int, msg string, err error) *ProviderError {
	return &ProviderError{
		Retryable:  true,
		StatusCode: statusCode,
		Message:    msg,
		Err:        err,
	}
}

// NewPermanentError creates a non-retryable ProviderError.
func NewPermanentError(statusCode int, msg string, err error) *ProviderError {
	return &ProviderError{
		Retryable:  false,
		StatusCode: statusCode,
		Message:    msg,
		Err:        err,
	}
}

// IsRetryable reports whether err is a retryable ProviderError.
func IsRetryable(err error) bool {
	var pe *ProviderError
	if errors.As(err, &pe) {
		return pe.Retryable
	}
	return false
}

// IsPermanent reports whether err is a non-retryable ProviderError.
func IsPermanent(err error) bool {
	var pe *ProviderError
	if errors.As(err, &pe) {
		return !pe.Retryable
	}
	return false
}
