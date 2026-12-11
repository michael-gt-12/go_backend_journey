package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "supportdesk_ai/Domain"
)

// PostgresTicketRepository implements domain.TicketRepository using pgxpool.
type PostgresTicketRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresTicketRepository creates a PostgreSQL-backed TicketRepository.
func NewPostgresTicketRepository(pool *pgxpool.Pool) *PostgresTicketRepository {
	return &PostgresTicketRepository{pool: pool}
}

// IngestWebhookTicket saves a webhook_event and a ticket atomically, returning Replay=true on duplicate event_id.
func (r *PostgresTicketRepository) IngestWebhookTicket(ctx context.Context, input domain.WebhookTicketInput) (domain.WebhookIngestResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.WebhookIngestResult{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existingID string
	err = tx.QueryRow(ctx,
		`SELECT ticket_id::text FROM webhook_events WHERE event_id = $1`,
		input.EventID,
	).Scan(&existingID)
	if err == nil {
		return domain.WebhookIngestResult{TicketID: existingID, Replay: true}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.WebhookIngestResult{}, fmt.Errorf("lookup webhook event: %w", err)
	}

	var ticketID string
	err = tx.QueryRow(ctx,
		`INSERT INTO tickets (subject, body, customer_email, status)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id::text`,
		input.Subject,
		input.Body,
		input.CustomerEmail,
		string(domain.StatusReceived),
	).Scan(&ticketID)
	if err != nil {
		return domain.WebhookIngestResult{}, fmt.Errorf("insert ticket: %w", err)
	}

	var insertedTicketID string
	err = tx.QueryRow(ctx,
		`INSERT INTO webhook_events (event_id, ticket_id)
		 VALUES ($1, $2)
		 ON CONFLICT (event_id) DO NOTHING
		 RETURNING ticket_id::text`,
		input.EventID,
		ticketID,
	).Scan(&insertedTicketID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Another concurrent transaction inserted this event_id first; roll back our ticket and return the winner's ticket_id.
		_ = tx.Rollback(ctx)
		if lookupErr := r.pool.QueryRow(ctx,
			`SELECT ticket_id::text FROM webhook_events WHERE event_id = $1`,
			input.EventID,
		).Scan(&existingID); lookupErr != nil {
			return domain.WebhookIngestResult{}, fmt.Errorf("lookup concurrent webhook event: %w", lookupErr)
		}
		return domain.WebhookIngestResult{TicketID: existingID, Replay: true}, nil
	}
	if err != nil {
		return domain.WebhookIngestResult{}, fmt.Errorf("insert webhook event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.WebhookIngestResult{}, fmt.Errorf("commit webhook tx: %w", err)
	}
	return domain.WebhookIngestResult{TicketID: insertedTicketID, Replay: false}, nil
}

// ClaimNextTicket atomically claims the oldest received ticket using FOR UPDATE SKIP LOCKED.
func (r *PostgresTicketRepository) ClaimNextTicket(ctx context.Context) (*domain.Ticket, error) {
	var t domain.Ticket
	var status string
	err := r.pool.QueryRow(ctx, `
		WITH next_ticket AS (
			SELECT id
			FROM tickets
			WHERE status = $1
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		UPDATE tickets t
		SET status = $2,
		    attempts = t.attempts + 1,
		    claimed_at = now(),
		    updated_at = now()
		FROM next_ticket nt
		WHERE t.id = nt.id
		RETURNING t.id::text, t.subject, t.body, t.customer_email, t.status, t.attempts, t.claimed_at, t.created_at, t.updated_at
	`, string(domain.StatusReceived), string(domain.StatusProcessing)).Scan(
		&t.ID,
		&t.Subject,
		&t.Body,
		&t.CustomerEmail,
		&status,
		&t.Attempts,
		&t.ClaimedAt,
		&t.CreatedAt,
		&t.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim next ticket: %w", err)
	}
	t.Status = domain.TicketStatus(status)
	return &t, nil
}

