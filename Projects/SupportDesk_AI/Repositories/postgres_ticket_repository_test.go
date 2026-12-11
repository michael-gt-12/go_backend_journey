package repositories

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
)

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping Postgres integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	require.NoError(t, pool.Ping(ctx))

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "TRUNCATE TABLE triage_results, webhook_events, tickets RESTART IDENTITY CASCADE")
		pool.Close()
	})
	_, err = pool.Exec(ctx, "TRUNCATE TABLE triage_results, webhook_events, tickets RESTART IDENTITY CASCADE")
	require.NoError(t, err)

	return pool
}

func TestPostgresTicketRepository_IngestIdempotencyAndClaim(t *testing.T) {
	pool := openTestPool(t)
	repo := NewPostgresTicketRepository(pool)
	ctx := context.Background()

	input := domain.WebhookTicketInput{
		EventID:       "evt_pg_1001",
		Subject:       "Cannot log in",
		Body:          "Getting 500 on login.",
		CustomerEmail: "user@example.com",
	}

	first, err := repo.IngestWebhookTicket(ctx, input)
	require.NoError(t, err)
	require.False(t, first.Replay)
	require.NotEmpty(t, first.TicketID)

	// Replay with same event_id must return the same ticket ID and create no new ticket.
	second, err := repo.IngestWebhookTicket(ctx, input)
	require.NoError(t, err)
	require.True(t, second.Replay)
	require.Equal(t, first.TicketID, second.TicketID)

	var ticketCount int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM tickets").Scan(&ticketCount)
	require.NoError(t, err)
	require.Equal(t, 1, ticketCount)

	// ClaimNextTicket should claim the ticket once and mark it processing.
	claimed, err := repo.ClaimNextTicket(ctx)
	require.NoError(t, err)
	require.NotNil(t, claimed)
	require.Equal(t, first.TicketID, claimed.ID)
	require.Equal(t, domain.StatusProcessing, claimed.Status)
	require.Equal(t, 1, claimed.Attempts)
	require.NotNil(t, claimed.ClaimedAt)

	// No more received tickets should remain.
	none, err := repo.ClaimNextTicket(ctx)
	require.NoError(t, err)
	require.Nil(t, none)
}

