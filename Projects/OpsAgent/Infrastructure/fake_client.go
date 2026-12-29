package infrastructure

import (
	"context"
	"fmt"
	"sync"

	domain "opsagent/Domain"
)

// FakeClient replays a scripted sequence of domain.Response values for deterministic testing (FR-12).
type FakeClient struct {
	mu       sync.Mutex
	script   []domain.Response
	index    int
	requests []domain.Request
}

// NewFakeClient constructs a scripted FakeClient.
func NewFakeClient(script ...domain.Response) *FakeClient {
	return &FakeClient{
		script: append([]domain.Response(nil), script...),
	}
}

// Complete records the incoming request and returns the next scripted response.
func (c *FakeClient) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	if err := ctx.Err(); err != nil {
		return domain.Response{}, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.requests = append(c.requests, req)
	if len(c.script) == 0 {
		return domain.Response{
			Content:      "fake default answer",
			InputTokens:  10,
			OutputTokens: 5,
		}, nil
	}
	if c.index >= len(c.script) {
		return domain.Response{}, fmt.Errorf("%w: fake script exhausted after %d calls", domain.ErrUpstreamError, c.index)
	}

	resp := c.script[c.index]
	c.index++
	if resp.InputTokens == 0 {
		resp.InputTokens = 10
	}
	if resp.OutputTokens == 0 {
		resp.OutputTokens = 5
	}
	return resp, nil
}

// Requests returns a copy of all requests received by FakeClient.
func (c *FakeClient) Requests() []domain.Request {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]domain.Request, len(c.requests))
	copy(out, c.requests)
	return out
}
