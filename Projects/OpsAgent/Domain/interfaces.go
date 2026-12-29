package domain

import (
	"context"
	"encoding/json"
)

// LLMClient calls an LLM provider (or scripted FakeClient in tests/CI).
type LLMClient interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

// ToolExecutor exposes registered tool specs and executes validated tool calls.
type ToolExecutor interface {
	Specs() []ToolSpec
	Execute(ctx context.Context, caller Caller, name string, rawArgs json.RawMessage) (any, error)
}

// OpsReadRepository executes fixed, parameterised read-only queries for ops tools.
type OpsReadRepository interface {
	GetOrder(ctx context.Context, orderNumber int) (Order, error)
	GetStock(ctx context.Context, sku string) (Product, error)
}
