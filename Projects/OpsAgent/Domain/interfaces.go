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

// PasswordHasher hashes and verifies user passwords.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) error
}

// JWTService issues and validates JWT access tokens.
type JWTService interface {
	GenerateToken(user User) (string, error)
	ParseToken(token string) (Caller, error)
}

// UserRepository persists users and enforces first-user-manager role assignment.
type UserRepository interface {
	CreateUser(ctx context.Context, username, passwordHash string) (User, error)
	GetByUsername(ctx context.Context, username string) (User, error)
}

// ConversationRepository persists conversations, messages, and tool calls.
type ConversationRepository interface {
	CreateConversation(ctx context.Context, userID string) (Conversation, error)
	GetConversationByIDForUser(ctx context.Context, conversationID, userID string) (ConversationDetail, error)
	AddMessage(ctx context.Context, conversationID, role, content string) (SavedMessage, error)
	GetRecentMessages(ctx context.Context, conversationID string, limit int) ([]SavedMessage, error)
	SaveToolCall(ctx context.Context, tc SavedToolCall) error
}

// AuthUsecase handles user registration and login.
type AuthUsecase interface {
	Register(ctx context.Context, username, password string) (User, error)
	Login(ctx context.Context, username, password string) (string, User, error)
}

// ChatUsecase handles authenticated /chat runs and conversation lookups.
type ChatUsecase interface {
	Chat(ctx context.Context, caller Caller, requestID string, req ChatRequest) (ChatResponse, error)
	GetConversation(ctx context.Context, caller Caller, conversationID string) (ConversationDetail, error)
}

// ApprovalRepository manages pending_actions and refunds transactionally.
type ApprovalRepository interface {
	GetOrderRefundSummary(ctx context.Context, orderNumber int) (totalCents int64, refundedCents int64, err error)
	CreatePendingRefund(ctx context.Context, requestedBy, requestID, conversationID string, proposal RefundDraftProposal) (PendingAction, error)
	ListPendingActions(ctx context.Context, status string) ([]PendingAction, error)
	ApproveAction(ctx context.Context, actionID, decidedBy, requestID string) (PendingAction, Refund, error)
	RejectAction(ctx context.Context, actionID, decidedBy, reason, requestID string) (PendingAction, error)
}

// AuditRepository appends and queries immutable audit_log entries (FR-30, FR-31).
type AuditRepository interface {
	Record(ctx context.Context, entry AuditEntry) error
	List(ctx context.Context, requestID, conversationID string) ([]AuditEntry, error)
}

// ApprovalUsecase handles manager approval/rejection and audit queries.
type ApprovalUsecase interface {
	ListApprovals(ctx context.Context, status string) ([]PendingAction, error)
	Approve(ctx context.Context, caller Caller, actionID, requestID string) (PendingAction, Refund, error)
	Reject(ctx context.Context, caller Caller, actionID, reason, requestID string) (PendingAction, error)
	ListAudit(ctx context.Context, requestID, conversationID string) ([]AuditEntry, error)
}
