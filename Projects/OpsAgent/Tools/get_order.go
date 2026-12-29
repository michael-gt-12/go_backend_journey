package tools

import (
	"context"
	"encoding/json"
	"fmt"

	domain "opsagent/Domain"
)

type getOrderArgs struct {
	OrderNumber int `json:"order_number"`
}

// NewGetOrderTool constructs the read-only get_order tool.
func NewGetOrderTool(repo domain.OpsReadRepository) domain.Tool {
	return domain.Tool{
		Name:        "get_order",
		Description: "Look up an order by order_number, returning status, items, total_cents, customer_name, and note.",
		Schema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"order_number": { "type": "integer" }
			},
			"required": ["order_number"],
			"additionalProperties": false
		}`),
		ReadOnly: true,
		Roles:    []string{"staff", "manager"},
		Handler: func(ctx context.Context, caller domain.Caller, rawArgs json.RawMessage) (any, error) {
			if !isAllowedStaffOrManager(caller.Role) {
				return nil, fmt.Errorf("%w: role %q not permitted", domain.ErrForbidden, caller.Role)
			}
			var args getOrderArgs
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return nil, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			if args.OrderNumber <= 0 {
				return nil, fmt.Errorf("%w: order_number must be positive", domain.ErrInvalidInput)
			}
			return repo.GetOrder(ctx, args.OrderNumber)
		},
	}
}
