package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	domain "opsagent/Domain"
)

type getStockArgs struct {
	SKU string `json:"sku"`
}

// NewGetStockTool constructs the read-only get_stock tool.
func NewGetStockTool(repo domain.OpsReadRepository) domain.Tool {
	return domain.Tool{
		Name:        "get_stock",
		Description: "Look up inventory stock for a product SKU, returning product name and quantity.",
		Schema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"sku": { "type": "string" }
			},
			"required": ["sku"],
			"additionalProperties": false
		}`),
		ReadOnly: true,
		Roles:    []string{"staff", "manager"},
		Handler: func(ctx context.Context, caller domain.Caller, rawArgs json.RawMessage) (any, error) {
			if !isAllowedStaffOrManager(caller.Role) {
				return nil, fmt.Errorf("%w: role %q not permitted", domain.ErrForbidden, caller.Role)
			}
			var args getStockArgs
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return nil, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			sku := strings.TrimSpace(args.SKU)
			if sku == "" {
				return nil, fmt.Errorf("%w: sku is required", domain.ErrInvalidInput)
			}
			return repo.GetStock(ctx, sku)
		},
	}
}
