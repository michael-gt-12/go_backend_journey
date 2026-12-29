package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	domain "opsagent/Domain"
)

type stubOpsRepo struct {
	orders   map[int]domain.Order
	products map[string]domain.Product
}

func (s *stubOpsRepo) GetOrder(_ context.Context, orderNumber int) (domain.Order, error) {
	o, ok := s.orders[orderNumber]
	if !ok {
		return domain.Order{}, domain.ErrNotFound
	}
	return o, nil
}

func (s *stubOpsRepo) GetStock(_ context.Context, sku string) (domain.Product, error) {
	p, ok := s.products[sku]
	if !ok {
		return domain.Product{}, domain.ErrNotFound
	}
	return p, nil
}

func TestRegistry_DuplicateToolFails(t *testing.T) {
	reg := NewRegistry()
	repo := &stubOpsRepo{}
	require.NoError(t, reg.Register(NewGetOrderTool(repo)))
	err := reg.Register(NewGetOrderTool(repo))
	require.ErrorIs(t, err, domain.ErrDuplicateTool)
	require.Panics(t, func() {
		reg.MustRegister(NewGetOrderTool(repo))
	})
}

func TestRegistry_SchemaValidationAndRoles(t *testing.T) {
	repo := &stubOpsRepo{
		orders: map[int]domain.Order{
			1042: {Number: 1042, CustomerName: "Liya Kebede", Status: "shipped", TotalCents: 16400},
		},
		products: map[string]domain.Product{
			"SKU-101": {SKU: "SKU-101", Name: "Wireless Barcode Scanner", Quantity: 42},
		},
	}
	reg := NewRegistry()
	reg.MustRegister(NewGetOrderTool(repo))
	reg.MustRegister(NewGetStockTool(repo))

	staff := domain.Caller{UserID: "u1", Role: "staff"}

	// Valid calls succeed.
	resOrder, err := reg.Execute(context.Background(), staff, "get_order", json.RawMessage(`{"order_number":1042}`))
	require.NoError(t, err)
	require.Equal(t, "shipped", resOrder.(domain.Order).Status)

	resStock, err := reg.Execute(context.Background(), staff, "get_stock", json.RawMessage(`{"sku":"SKU-101"}`))
	require.NoError(t, err)
	require.Equal(t, 42, resStock.(domain.Product).Quantity)

	// Unknown fields rejected (FR-8).
	_, err = reg.Execute(context.Background(), staff, "get_order", json.RawMessage(`{"order_number":1042,"extra":"bad"}`))
	require.ErrorIs(t, err, domain.ErrInvalidInput)

	// Wrong type rejected (FR-8).
	_, err = reg.Execute(context.Background(), staff, "get_order", json.RawMessage(`{"order_number":"1042"}`))
	require.ErrorIs(t, err, domain.ErrInvalidInput)

	// Missing required field rejected (FR-8).
	_, err = reg.Execute(context.Background(), staff, "get_stock", json.RawMessage(`{}`))
	require.ErrorIs(t, err, domain.ErrInvalidInput)

	// Unknown tool rejected.
	_, err = reg.Execute(context.Background(), staff, "drop_table", json.RawMessage(`{}`))
	require.ErrorIs(t, err, domain.ErrUnknownTool)

	// Unauthorized role rejected both by registry and handler (FR-9).
	guest := domain.Caller{UserID: "u2", Role: "guest"}
	_, err = reg.Execute(context.Background(), guest, "get_order", json.RawMessage(`{"order_number":1042}`))
	require.ErrorIs(t, err, domain.ErrForbidden)

	orderTool := NewGetOrderTool(repo)
	_, err = orderTool.Handler(context.Background(), guest, json.RawMessage(`{"order_number":1042}`))
	require.ErrorIs(t, err, domain.ErrForbidden)
}
