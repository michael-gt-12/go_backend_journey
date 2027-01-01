package domain

import (
	"context"
	"encoding/json"
	"time"
)

// User represents an authenticated OpsAgent staff member or manager.
type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

// Conversation represents a user's chat thread.
type Conversation struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

// SavedMessage is a persisted user or assistant turn.
type SavedMessage struct {
	ID             string    `json:"id"`
	ConversationID string    `json:"conversation_id"`
	Role           string    `json:"role"`
	Content        string    `json:"content"`
	CreatedAt      time.Time `json:"created_at"`
}

// ConversationDetail bundles a conversation with its persisted messages.
type ConversationDetail struct {
	Conversation
	Messages []SavedMessage `json:"messages"`
}

// SavedToolCall represents a persisted tool_calls row (FR-19).
type SavedToolCall struct {
	ID             string          `json:"id"`
	ConversationID string          `json:"conversation_id"`
	RequestID      string          `json:"request_id"`
	Step           int             `json:"step"`
	Name           string          `json:"name"`
	Arguments      json.RawMessage `json:"arguments"`
	Result         json.RawMessage `json:"result"`
	Status         string          `json:"status"`
	DurationMS     int             `json:"duration_ms"`
	CreatedAt      time.Time       `json:"created_at"`
}

// ChatRequest is the payload for POST /chat (FR-3).
type ChatRequest struct {
	Message        string `json:"message"`
	ConversationID string `json:"conversation_id"`
}

// ChatResponse is the payload returned by POST /chat (FR-4).
type ChatResponse struct {
	ConversationID  string           `json:"conversation_id"`
	Answer          string           `json:"answer"`
	ToolCalls       []ToolCallRecord `json:"tool_calls"`
	PendingActionID *string          `json:"pending_action_id,omitempty"`
	StopReason      string           `json:"stop_reason"`
}

// Caller represents the authenticated user invoking an agent run or tool.
type Caller struct {
	UserID string
	Role   string
}

// ToolSpec describes a tool sent to the LLM provider.
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

// Tool defines a registered Go tool executable by the agent loop.
type Tool struct {
	Name        string
	Description string
	Schema      json.RawMessage
	ReadOnly    bool
	Roles       []string
	Handler     func(ctx context.Context, caller Caller, args json.RawMessage) (any, error)
}

// ToolCall represents a single tool invocation requested by the model.
type ToolCall struct {
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

// ToolResult represents the output of a tool execution sent back to the model.
type ToolResult struct {
	CallID  string `json:"call_id"`
	Name    string `json:"name"`
	Content string `json:"content"`
	IsError bool   `json:"is_error,omitempty"`
}

// Message is a single turn in the agent loop conversation.
type Message struct {
	Role       string      `json:"role"` // "user", "assistant", "tool"
	Content    string      `json:"content,omitempty"`
	ToolCalls  []ToolCall  `json:"tool_calls,omitempty"`
	ToolResult *ToolResult `json:"tool_result,omitempty"`
	Raw        any         `json:"-"`
}

// Request is the normalized provider-agnostic LLM request.
type Request struct {
	System   string
	Messages []Message
	Tools    []ToolSpec
}

// Response is the normalized provider-agnostic LLM response.
type Response struct {
	Content      string
	ToolCalls    []ToolCall
	InputTokens  int
	OutputTokens int
	Raw          any
}

// OrderItem is a line item inside an order.
type OrderItem struct {
	SKU            string `json:"sku"`
	ProductName    string `json:"product_name"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

// Order represents a customer order returned by get_order.
type Order struct {
	Number       int         `json:"number"`
	CustomerName string      `json:"customer_name"`
	Status       string      `json:"status"`
	TotalCents   int64       `json:"total_cents"`
	Note         string      `json:"note"`
	Items        []OrderItem `json:"items"`
}

// Product represents inventory stock returned by get_stock.
type Product struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
}

// ToolCallRecord summarizes a tool call executed during a run.
type ToolCallRecord struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// AgentRunResult is the output of a single agent run.
type AgentRunResult struct {
	Answer          string           `json:"answer"`
	ToolCalls       []ToolCallRecord `json:"tool_calls"`
	PendingActionID *string          `json:"pending_action_id,omitempty"`
	StopReason      string           `json:"stop_reason"`
}

// RefundDraftProposal is returned by the draft_refund tool; only the usecase persists it (FR-22).
type RefundDraftProposal struct {
	OrderNumber int    `json:"order_number"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

// PendingAction represents a row in pending_actions.
type PendingAction struct {
	ID           string          `json:"id"`
	Type         string          `json:"type"`
	Payload      json.RawMessage `json:"payload"`
	Status       string          `json:"status"`
	RequestedBy  string          `json:"requested_by"`
	DecidedBy    *string         `json:"decided_by,omitempty"`
	RejectReason string          `json:"reject_reason,omitempty"`
	RequestID    string          `json:"request_id"`
	CreatedAt    time.Time       `json:"created_at"`
	DecidedAt    *time.Time      `json:"decided_at,omitempty"`
}

// Refund represents an executed refund row in refunds.
type Refund struct {
	ID          string    `json:"id"`
	OrderNumber int       `json:"order_number"`
	AmountCents int64     `json:"amount_cents"`
	ActionID    string    `json:"action_id"`
	CreatedAt   time.Time `json:"created_at"`
}

// AuditEntry represents a row in audit_log (FR-30).
type AuditEntry struct {
	ID             int64           `json:"id"`
	At             time.Time       `json:"at"`
	UserID         *string         `json:"user_id,omitempty"`
	RequestID      string          `json:"request_id"`
	ConversationID *string         `json:"conversation_id,omitempty"`
	Event          string          `json:"event"`
	Details        json.RawMessage `json:"details"`
}
