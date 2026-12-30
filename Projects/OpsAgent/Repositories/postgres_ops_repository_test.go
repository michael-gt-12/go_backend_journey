package repositories

import (
	"context"
	"encoding/json"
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

	// User registration (first manager, second staff) + conversation isolation + tool_calls.
	_, err = pool.Exec(ctx, "TRUNCATE TABLE tool_calls, messages, conversations, users RESTART IDENTITY CASCADE")
	require.NoError(t, err)

	userRepo := NewPostgresUserRepository(pool)
	convRepo := NewPostgresConversationRepository(pool)

	u1, err := userRepo.CreateUser(ctx, "mgr1", "hash1")
	require.NoError(t, err)
	require.Equal(t, "manager", u1.Role)

	u2, err := userRepo.CreateUser(ctx, "staff1", "hash2")
	require.NoError(t, err)
	require.Equal(t, "staff", u2.Role)

	_, err = userRepo.CreateUser(ctx, "mgr1", "hash3")
	require.ErrorIs(t, err, domain.ErrConflict)

	conv, err := convRepo.CreateConversation(ctx, u1.ID)
	require.NoError(t, err)
	_, err = convRepo.AddMessage(ctx, conv.ID, "user", "Where is order 1042?")
	require.NoError(t, err)
	_, err = convRepo.AddMessage(ctx, conv.ID, "assistant", "It is shipped.")
	require.NoError(t, err)

	recent, err := convRepo.GetRecentMessages(ctx, conv.ID, 1)
	require.NoError(t, err)
	require.Len(t, recent, 1)
	require.Equal(t, "It is shipped.", recent[0].Content)

	_, err = convRepo.GetConversationByIDForUser(ctx, conv.ID, u2.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)

	require.NoError(t, convRepo.SaveToolCall(ctx, domain.SavedToolCall{
		ConversationID: conv.ID,
		RequestID:      "req_1",
		Step:           1,
		Name:           "get_order",
		Arguments:      json.RawMessage(`{"order_number":1042}`),
		Result:         json.RawMessage(`{"status":"shipped"}`),
		Status:         "ok",
		DurationMS:     4,
	}))
}
