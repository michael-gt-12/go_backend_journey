package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "opsagent/Domain"
)

// PostgresApprovalRepository manages pending_actions, refunds, and transactional audit entries.
type PostgresApprovalRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresApprovalRepository constructs a PostgresApprovalRepository.
func NewPostgresApprovalRepository(pool *pgxpool.Pool) *PostgresApprovalRepository {
	return &PostgresApprovalRepository{pool: pool}
}

func (r *PostgresApprovalRepository) GetOrderRefundSummary(ctx context.Context, orderNumber int) (int64, int64, error) {
	var totalCents int64
	err := r.pool.QueryRow(ctx, `SELECT total_cents FROM orders WHERE number = $1`, orderNumber).Scan(&totalCents)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, fmt.Errorf("%w: order %d not found", domain.ErrNotFound, orderNumber)
		}
		return 0, 0, fmt.Errorf("query order total: %w", err)
	}

	var earlierRefunds int64
	err = r.pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM refunds WHERE order_number = $1`, orderNumber).Scan(&earlierRefunds)
	if err != nil {
		return 0, 0, fmt.Errorf("sum earlier refunds: %w", err)
	}
	return totalCents, earlierRefunds, nil
}

func (r *PostgresApprovalRepository) CreatePendingRefund(ctx context.Context, requestedBy, requestID, conversationID string, proposal domain.RefundDraftProposal) (domain.PendingAction, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.PendingAction{}, fmt.Errorf("begin pending refund tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var totalCents int64
	err = tx.QueryRow(ctx, `SELECT total_cents FROM orders WHERE number = $1`, proposal.OrderNumber).Scan(&totalCents)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.PendingAction{}, fmt.Errorf("%w: order %d not found", domain.ErrNotFound, proposal.OrderNumber)
		}
		return domain.PendingAction{}, fmt.Errorf("query order total: %w", err)
	}

	var earlierRefunds int64
	err = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM refunds WHERE order_number = $1`, proposal.OrderNumber).Scan(&earlierRefunds)
	if err != nil {
		return domain.PendingAction{}, fmt.Errorf("sum earlier refunds: %w", err)
	}
	if proposal.AmountCents <= 0 || proposal.AmountCents > totalCents-earlierRefunds {
		return domain.PendingAction{}, fmt.Errorf("%w: refund amount %d exceeds remaining refundable total %d", domain.ErrInvalidInput, proposal.AmountCents, totalCents-earlierRefunds)
	}

	payloadBytes, err := json.Marshal(proposal)
	if err != nil {
		return domain.PendingAction{}, fmt.Errorf("marshal refund payload: %w", err)
	}

	var act domain.PendingAction
	err = tx.QueryRow(ctx, `
		INSERT INTO pending_actions (type, payload, status, requested_by, request_id)
		VALUES ('refund', $1, 'pending', $2, $3)
		RETURNING id, type, payload, status, requested_by, decided_by, reject_reason, request_id, created_at, decided_at
	`, payloadBytes, requestedBy, requestID).Scan(
		&act.ID, &act.Type, &act.Payload, &act.Status, &act.RequestedBy,
		&act.DecidedBy, &act.RejectReason, &act.RequestID, &act.CreatedAt, &act.DecidedAt,
	)
	if err != nil {
		return domain.PendingAction{}, fmt.Errorf("insert pending action: %w", err)
	}

	var convPtr *string
	if conversationID != "" {
		convPtr = &conversationID
	}
	details, _ := json.Marshal(map[string]any{
		"action_id":    act.ID,
		"order_number": proposal.OrderNumber,
		"amount_cents": proposal.AmountCents,
		"reason":       proposal.Reason,
	})
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (user_id, request_id, conversation_id, event, details)
		VALUES ($1, $2, $3, 'action_drafted', $4)
	`, requestedBy, requestID, convPtr, details); err != nil {
		return domain.PendingAction{}, fmt.Errorf("insert action_drafted audit: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.PendingAction{}, fmt.Errorf("commit pending refund tx: %w", err)
	}
	return act, nil
}

func (r *PostgresApprovalRepository) ListPendingActions(ctx context.Context, status string) ([]domain.PendingAction, error) {
	query := `
		SELECT id, type, payload, status, requested_by, decided_by, reject_reason, request_id, created_at, decided_at
		FROM pending_actions
	`
	var args []any
	if status != "" {
		query += ` WHERE status = $1`
		args = append(args, status)
	}
	query += ` ORDER BY created_at DESC`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list pending actions: %w", err)
	}
	defer rows.Close()

	var out []domain.PendingAction
	for rows.Next() {
		var act domain.PendingAction
		if err := rows.Scan(
			&act.ID, &act.Type, &act.Payload, &act.Status, &act.RequestedBy,
			&act.DecidedBy, &act.RejectReason, &act.RequestID, &act.CreatedAt, &act.DecidedAt,
		); err != nil {
			return nil, fmt.Errorf("scan pending action: %w", err)
		}
		out = append(out, act)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending actions: %w", err)
	}
	if out == nil {
		out = []domain.PendingAction{}
	}
	return out, nil
}

// ApproveAction executes a pending refund atomically in one transaction (FR-27, FR-28, FR-29a).
func (r *PostgresApprovalRepository) ApproveAction(ctx context.Context, actionID, decidedBy, requestID string) (domain.PendingAction, domain.Refund, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("begin approve tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var act domain.PendingAction
	err = tx.QueryRow(ctx, `
		SELECT id, type, payload, status, requested_by, decided_by, reject_reason, request_id, created_at, decided_at
		FROM pending_actions
		WHERE id = $1
		FOR UPDATE
	`, actionID).Scan(
		&act.ID, &act.Type, &act.Payload, &act.Status, &act.RequestedBy,
		&act.DecidedBy, &act.RejectReason, &act.RequestID, &act.CreatedAt, &act.DecidedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDErr(err) {
			return domain.PendingAction{}, domain.Refund{}, domain.ErrNotFound
		}
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("lock pending action: %w", err)
	}

	if act.Status != "pending" {
		return domain.PendingAction{}, domain.Refund{}, domain.ErrActionConflict
	}
	if act.RequestedBy == decidedBy {
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("%w: cannot approve your own requested action", domain.ErrForbidden)
	}

	var payload domain.RefundDraftProposal
	if err := json.Unmarshal(act.Payload, &payload); err != nil {
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("decode action payload: %w", err)
	}

	// Lock the order row and re-check remaining refundable amount.
	var totalCents int64
	err = tx.QueryRow(ctx, `SELECT total_cents FROM orders WHERE number = $1 FOR UPDATE`, payload.OrderNumber).Scan(&totalCents)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.PendingAction{}, domain.Refund{}, domain.ErrNotFound
		}
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("lock order: %w", err)
	}

	var earlierRefunds int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM refunds WHERE order_number = $1`, payload.OrderNumber).Scan(&earlierRefunds); err != nil {
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("sum refunds: %w", err)
	}
	if payload.AmountCents <= 0 || payload.AmountCents > totalCents-earlierRefunds {
		return domain.PendingAction{}, domain.Refund{}, domain.ErrActionConflict
	}

	var refund domain.Refund
	err = tx.QueryRow(ctx, `
		INSERT INTO refunds (order_number, amount_cents, action_id)
		VALUES ($1, $2, $3)
		RETURNING id, order_number, amount_cents, action_id, created_at
	`, payload.OrderNumber, payload.AmountCents, act.ID).Scan(
		&refund.ID, &refund.OrderNumber, &refund.AmountCents, &refund.ActionID, &refund.CreatedAt,
	)
	if err != nil {
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("insert refund: %w", err)
	}

	err = tx.QueryRow(ctx, `
		UPDATE pending_actions
		SET status = 'executed', decided_by = $2, decided_at = now()
		WHERE id = $1
		RETURNING id, type, payload, status, requested_by, decided_by, reject_reason, request_id, created_at, decided_at
	`, act.ID, decidedBy).Scan(
		&act.ID, &act.Type, &act.Payload, &act.Status, &act.RequestedBy,
		&act.DecidedBy, &act.RejectReason, &act.RequestID, &act.CreatedAt, &act.DecidedAt,
	)
	if err != nil {
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("update pending action: %w", err)
	}

	convID, err := lookupDraftConversationID(ctx, tx, act.ID)
	if err != nil {
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("lookup draft conversation_id: %w", err)
	}

	details, _ := json.Marshal(map[string]any{
		"action_id":    act.ID,
		"refund_id":    refund.ID,
		"order_number": refund.OrderNumber,
		"amount_cents": refund.AmountCents,
	})
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (user_id, request_id, conversation_id, event, details)
		VALUES ($1, $2, $3, 'action_approved', $4), ($1, $2, $3, 'action_executed', $4)
	`, decidedBy, requestID, convID, details); err != nil {
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("insert approval audit: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.PendingAction{}, domain.Refund{}, fmt.Errorf("commit approve tx: %w", err)
	}
	return act, refund, nil
}

func (r *PostgresApprovalRepository) RejectAction(ctx context.Context, actionID, decidedBy, reason, requestID string) (domain.PendingAction, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.PendingAction{}, fmt.Errorf("begin reject tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var act domain.PendingAction
	err = tx.QueryRow(ctx, `
		SELECT id, status
		FROM pending_actions
		WHERE id = $1
		FOR UPDATE
	`, actionID).Scan(&act.ID, &act.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDErr(err) {
			return domain.PendingAction{}, domain.ErrNotFound
		}
		return domain.PendingAction{}, fmt.Errorf("lock pending action: %w", err)
	}

	if act.Status != "pending" {
		return domain.PendingAction{}, domain.ErrActionConflict
	}

	err = tx.QueryRow(ctx, `
		UPDATE pending_actions
		SET status = 'rejected', decided_by = $2, reject_reason = $3, decided_at = now()
		WHERE id = $1
		RETURNING id, type, payload, status, requested_by, decided_by, reject_reason, request_id, created_at, decided_at
	`, actionID, decidedBy, reason).Scan(
		&act.ID, &act.Type, &act.Payload, &act.Status, &act.RequestedBy,
		&act.DecidedBy, &act.RejectReason, &act.RequestID, &act.CreatedAt, &act.DecidedAt,
	)
	if err != nil {
		return domain.PendingAction{}, fmt.Errorf("update rejected action: %w", err)
	}

	convID, err := lookupDraftConversationID(ctx, tx, act.ID)
	if err != nil {
		return domain.PendingAction{}, fmt.Errorf("lookup draft conversation_id: %w", err)
	}

	details, _ := json.Marshal(map[string]any{
		"action_id": act.ID,
		"reason":    reason,
	})
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (user_id, request_id, conversation_id, event, details)
		VALUES ($1, $2, $3, 'action_rejected', $4)
	`, decidedBy, requestID, convID, details); err != nil {
		return domain.PendingAction{}, fmt.Errorf("insert reject audit: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.PendingAction{}, fmt.Errorf("commit reject tx: %w", err)
	}
	return act, nil
}

func lookupDraftConversationID(ctx context.Context, tx pgx.Tx, actionID string) (*string, error) {
	var convID *string
	err := tx.QueryRow(ctx, `
		SELECT conversation_id
		FROM audit_log
		WHERE event = 'action_drafted' AND details->>'action_id' = $1
		ORDER BY at DESC, id DESC
		LIMIT 1
	`, actionID).Scan(&convID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return convID, nil
}
