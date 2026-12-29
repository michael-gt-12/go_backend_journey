package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "opsagent/Domain"
)

// PostgresOpsRepository implements domain.OpsReadRepository using fixed parameterised queries.
type PostgresOpsRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresOpsRepository creates a PostgresOpsRepository.
func NewPostgresOpsRepository(pool *pgxpool.Pool) *PostgresOpsRepository {
	return &PostgresOpsRepository{pool: pool}
}

func (r *PostgresOpsRepository) GetOrder(ctx context.Context, orderNumber int) (domain.Order, error) {
	var o domain.Order
	err := r.pool.QueryRow(ctx, `
		SELECT number, customer_name, status, total_cents, note
		FROM orders
		WHERE number = $1
	`, orderNumber).Scan(&o.Number, &o.CustomerName, &o.Status, &o.TotalCents, &o.Note)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Order{}, fmt.Errorf("%w: order %d not found", domain.ErrNotFound, orderNumber)
		}
		return domain.Order{}, fmt.Errorf("query order: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT oi.sku, p.name, oi.quantity, oi.unit_price_cents
		FROM order_items oi
		JOIN products p ON p.sku = oi.sku
		WHERE oi.order_number = $1
		ORDER BY oi.sku ASC
	`, orderNumber)
	if err != nil {
		return domain.Order{}, fmt.Errorf("query order items: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item domain.OrderItem
		if err := rows.Scan(&item.SKU, &item.ProductName, &item.Quantity, &item.UnitPriceCents); err != nil {
			return domain.Order{}, fmt.Errorf("scan order item: %w", err)
		}
		o.Items = append(o.Items, item)
	}
	if err := rows.Err(); err != nil {
		return domain.Order{}, fmt.Errorf("iterate order items: %w", err)
	}
	return o, nil
}

func (r *PostgresOpsRepository) GetStock(ctx context.Context, sku string) (domain.Product, error) {
	var p domain.Product
	err := r.pool.QueryRow(ctx, `
		SELECT sku, name, quantity
		FROM products
		WHERE sku = $1
	`, sku).Scan(&p.SKU, &p.Name, &p.Quantity)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Product{}, fmt.Errorf("%w: product %s not found", domain.ErrNotFound, sku)
		}
		return domain.Product{}, fmt.Errorf("query stock: %w", err)
	}
	return p, nil
}
