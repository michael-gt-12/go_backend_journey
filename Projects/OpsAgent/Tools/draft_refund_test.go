package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	domain "opsagent/Domain"
)

func TestDraftRefundTool_ValidationAndProposal(t *testing.T) {
	repo := &stubOpsRepo{
		orders: map[int]domain.Order{
			1042: {Number: 1042, TotalCents: 16400},
		},
	}
	reg := NewRegistry()
	reg.MustRegister(NewDraftRefundTool(repo))

	staff := domain.Caller{UserID: "u-staff", Role: "staff"}

	// Valid draft returns RefundDraftProposal without touching DB.
	res, err := reg.Execute(context.Background(), staff, "draft_refund", json.RawMessage(`{"order_number":1042,"amount_cents":5000,"reason":"Damaged item"}`))
	require.NoError(t, err)
	prop, ok := res.(domain.RefundDraftProposal)
	require.True(t, ok)
	require.Equal(t, 1042, prop.OrderNumber)
	require.Equal(t, int64(5000), prop.AmountCents)
	require.Equal(t, "Damaged item", prop.Reason)

	// Amount > order total rejected (FR-25).
	_, err = reg.Execute(context.Background(), staff, "draft_refund", json.RawMessage(`{"order_number":1042,"amount_cents":20000,"reason":"Too much"}`))
	require.ErrorIs(t, err, domain.ErrInvalidInput)

	// Amount <= 0 rejected (FR-25).
	_, err = reg.Execute(context.Background(), staff, "draft_refund", json.RawMessage(`{"order_number":1042,"amount_cents":0,"reason":"Zero"}`))
	require.ErrorIs(t, err, domain.ErrInvalidInput)

	// Unknown order rejected.
	_, err = reg.Execute(context.Background(), staff, "draft_refund", json.RawMessage(`{"order_number":9999,"amount_cents":100,"reason":"Missing"}`))
	require.ErrorIs(t, err, domain.ErrNotFound)

	// Unknown field rejected (FR-8).
	_, err = reg.Execute(context.Background(), staff, "draft_refund", json.RawMessage(`{"order_number":1042,"amount_cents":100,"reason":"Test","execute":true}`))
	require.ErrorIs(t, err, domain.ErrInvalidInput)
}
