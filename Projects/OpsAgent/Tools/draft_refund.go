package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	domain "opsagent/Domain"
)

type draftRefundArgs struct {
	OrderNumber int    `json:"order_number"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

// NewDraftRefundTool constructs the draft_refund tool.
// It validates the order via the read-only role (FR-22) and returns a proposal;
// only the usecase persists the pending action with the application role.
func NewDraftRefundTool(repo domain.OpsReadRepository) domain.Tool {
	return domain.Tool{
		Name:        "draft_refund",
		Description: "Draft a refund request for a customer order. Creates a pending action awaiting manager approval; never executes a refund.",
		Schema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"order_number": { "type": "integer" },
				"amount_cents": { "type": "integer" },
				"reason": { "type": "string" }
			},
			"required": ["order_number", "amount_cents", "reason"],
			"additionalProperties": false
		}`),
		ReadOnly: false,
		Roles:    []string{"staff", "manager"},
		Handler: func(ctx context.Context, caller domain.Caller, rawArgs json.RawMessage) (any, error) {
			if !isAllowedStaffOrManager(caller.Role) {
				return nil, fmt.Errorf("%w: role %q not permitted", domain.ErrForbidden, caller.Role)
			}
			var args draftRefundArgs
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return nil, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			reason := strings.TrimSpace(args.Reason)
			if args.OrderNumber <= 0 || args.AmountCents <= 0 || reason == "" {
				return nil, fmt.Errorf("%w: order_number (>0), amount_cents (>0), and reason are required", domain.ErrInvalidInput)
			}

			order, err := repo.GetOrder(ctx, args.OrderNumber)
			if err != nil {
				return nil, err
			}
			if args.AmountCents > order.TotalCents {
				return nil, fmt.Errorf("%w: refund amount %d exceeds order total %d", domain.ErrInvalidInput, args.AmountCents, order.TotalCents)
			}

			return domain.RefundDraftProposal{
				OrderNumber: args.OrderNumber,
				AmountCents: args.AmountCents,
				Reason:      reason,
			}, nil
		},
	}
}
