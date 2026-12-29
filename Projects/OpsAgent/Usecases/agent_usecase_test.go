package usecases

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	domain "opsagent/Domain"
	infrastructure "opsagent/Infrastructure"
	tools "opsagent/Tools"
)

type testOpsRepo struct{}

func (testOpsRepo) GetOrder(_ context.Context, orderNumber int) (domain.Order, error) {
	if orderNumber == 1042 {
		return domain.Order{
			Number:       1042,
			CustomerName: "Liya Kebede",
			Status:       "shipped",
			TotalCents:   16400,
			Note:         "In transit via express courier",
		}, nil
	}
	return domain.Order{}, domain.ErrNotFound
}

func (testOpsRepo) GetStock(_ context.Context, sku string) (domain.Product, error) {
	if sku == "SKU-101" {
		return domain.Product{SKU: "SKU-101", Name: "Wireless Barcode Scanner", Quantity: 42}, nil
	}
	return domain.Product{}, domain.ErrNotFound
}

func TestAgentUsecase_ModelToolCallToolResultFinalAnswer(t *testing.T) {
	reg := tools.NewRegistry()
	repo := testOpsRepo{}
	reg.MustRegister(tools.NewGetOrderTool(repo))
	reg.MustRegister(tools.NewGetStockTool(repo))

	fakeLLM := infrastructure.NewFakeClient(
		// Step 1: model requests get_order(1042).
		domain.Response{
			ToolCalls: []domain.ToolCall{
				{
					ID:   "call_1",
					Name: "get_order",
					Args: json.RawMessage(`{"order_number":1042}`),
				},
			},
		},
		// Step 2: model receives tool result and gives final answer.
		domain.Response{
			Content: "Order 1042 for Liya Kebede is currently shipped (in transit via express courier).",
		},
	)

	uc := NewAgentUsecase(fakeLLM, reg, AgentConfig{
		SystemPrompt: "You are OpsAgent.",
		MaxSteps:     6,
	})

	res, err := uc.Run(context.Background(), domain.Caller{UserID: "u1", Role: "staff"}, "Where is order 1042?")
	require.NoError(t, err)
	require.Equal(t, "completed", res.StopReason)
	require.Contains(t, res.Answer, "Order 1042")
	require.Equal(t, []domain.ToolCallRecord{{Name: "get_order", Status: "ok"}}, res.ToolCalls)

	// Verify the model received the tool result in step 2.
	reqs := fakeLLM.Requests()
	require.Len(t, reqs, 2)
	require.Len(t, reqs[1].Messages, 3) // user -> assistant(tool_call) -> tool(result)
	require.Equal(t, "tool", reqs[1].Messages[2].Role)
	require.NotNil(t, reqs[1].Messages[2].ToolResult)
	require.False(t, reqs[1].Messages[2].ToolResult.IsError)
	require.Contains(t, reqs[1].Messages[2].ToolResult.Content, `"status":"shipped"`)
}
