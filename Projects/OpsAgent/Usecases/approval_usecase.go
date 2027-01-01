package usecases

import (
	"context"
	"fmt"
	"strings"

	domain "opsagent/Domain"
)

type approvalUsecase struct {
	approvals domain.ApprovalRepository
	audit     domain.AuditRepository
}

// NewApprovalUsecase constructs a domain.ApprovalUsecase.
func NewApprovalUsecase(approvals domain.ApprovalRepository, audit domain.AuditRepository) domain.ApprovalUsecase {
	return &approvalUsecase{
		approvals: approvals,
		audit:     audit,
	}
}

func (u *approvalUsecase) ListApprovals(ctx context.Context, status string) ([]domain.PendingAction, error) {
	s := strings.TrimSpace(status)
	switch s {
	case "", "pending", "executed", "rejected":
	default:
		return nil, fmt.Errorf("%w: status must be pending, executed, or rejected", domain.ErrInvalidInput)
	}
	return u.approvals.ListPendingActions(ctx, s)
}

func (u *approvalUsecase) Approve(ctx context.Context, caller domain.Caller, actionID, requestID string) (domain.PendingAction, domain.Refund, error) {
	if caller.Role != "manager" {
		return domain.PendingAction{}, domain.Refund{}, domain.ErrForbidden
	}
	return u.approvals.ApproveAction(ctx, actionID, caller.UserID, requestID)
}

func (u *approvalUsecase) Reject(ctx context.Context, caller domain.Caller, actionID, reason, requestID string) (domain.PendingAction, error) {
	if caller.Role != "manager" {
		return domain.PendingAction{}, domain.ErrForbidden
	}
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return domain.PendingAction{}, fmt.Errorf("%w: reject reason is required", domain.ErrInvalidInput)
	}
	return u.approvals.RejectAction(ctx, actionID, caller.UserID, trimmed, requestID)
}

func (u *approvalUsecase) ListAudit(ctx context.Context, requestID, conversationID string) ([]domain.AuditEntry, error) {
	return u.audit.List(ctx, requestID, conversationID)
}
