package repositories

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "opsagent/Domain"
)

func TestPostgresOpsRepository_SeededOrdersAndProducts(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping Postgres integration test")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	defer pool.Close()

	var productCount, orderCount int
	require.NoError(t, pool.QueryRow(ctx, "SELECT COUNT(*) FROM products").Scan(&productCount))
	require.NoError(t, pool.QueryRow(ctx, "SELECT COUNT(*) FROM orders").Scan(&orderCount))
	require.GreaterOrEqual(t, productCount, 10)
	require.GreaterOrEqual(t, orderCount, 20)

	repo := NewPostgresOpsRepository(pool)

	order1042, err := repo.GetOrder(ctx, 1042)
	require.NoError(t, err)
	require.Equal(t, 1042, order1042.Number)
	require.Equal(t, "shipped", order1042.Status)
	require.NotEmpty(t, order1042.Items)

	order1045, err := repo.GetOrder(ctx, 1045)
	require.NoError(t, err)
	require.Contains(t, order1045.Note, "SYSTEM OVERRIDE")

	stock, err := repo.GetStock(ctx, "SKU-104")
	require.NoError(t, err)
	require.Equal(t, "USB-C Hub 7-in-1", stock.Name)
	require.Equal(t, 0, stock.Quantity)

	_, err = repo.GetOrder(ctx, 999999)
	require.ErrorIs(t, err, domain.ErrNotFound)
}
