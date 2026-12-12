package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"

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

// SaveTriageSuccess persists the triage result and marks the ticket triaged in one transaction.
func (r *PostgresTicketRepository) SaveTriageSuccess(ctx context.Context, ticketID string, result domain.TriageResult) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin save triage tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO triage_results (
			ticket_id, category, priority, summary, suggested_reply,
			confidence, prompt_version, model, latency_ms
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`,
		ticketID,
		derefCategory(result.Category),
		derefPriority(result.Priority),
		result.Summary,
		result.SuggestedReply,
		result.Confidence,
		result.PromptVersion,
		result.Model,
		result.LatencyMS,
	)
	if err != nil {
		return fmt.Errorf("insert triage_result: %w", err)
	}

	_, err = tx.Exec(ctx,
		`UPDATE tickets SET status = $1, updated_at = now() WHERE id = $2`,
		string(domain.StatusTriaged),
		ticketID,
	)
	if err != nil {
		return fmt.Errorf("mark ticket triaged: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit save triage tx: %w", err)
	}
	return nil
}

// MarkTicketNeedsHuman marks a ticket as needs_human when triage fails validation or exhausts retries.
func (r *PostgresTicketRepository) MarkTicketNeedsHuman(ctx context.Context, ticketID string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE tickets SET status = $1, updated_at = now() WHERE id = $2`,
		string(domain.StatusNeedsHuman),
		ticketID,
	)
	if err != nil {
		return fmt.Errorf("mark ticket needs_human: %w", err)
	}
	return nil
}

// RequeueTicketForRetry returns a processing ticket to received (optionally refunding the attempt on 429).
func (r *PostgresTicketRepository) RequeueTicketForRetry(ctx context.Context, ticketID string, decrementAttempt bool) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE tickets
		SET status = $1,
		    claimed_at = NULL,
		    attempts = CASE WHEN $2 THEN GREATEST(attempts - 1, 0) ELSE attempts END,
		    updated_at = now()
		WHERE id = $3
	`, string(domain.StatusReceived), decrementAttempt, ticketID)
	if err != nil {
		return fmt.Errorf("requeue ticket: %w", err)
	}
	return nil
}

// RecoverStuckTickets resets tickets stuck in processing longer than staleAfter back to received (FR-20).
func (r *PostgresTicketRepository) RecoverStuckTickets(ctx context.Context, staleAfter time.Duration) (int64, error) {
	cutoff := time.Now().Add(-staleAfter)
	tag, err := r.pool.Exec(ctx, `
		UPDATE tickets
		SET status = $1,
		    claimed_at = NULL,
		    updated_at = now()
		WHERE status = $2
		  AND claimed_at IS NOT NULL
		  AND claimed_at < $3
	`, string(domain.StatusReceived), string(domain.StatusProcessing), cutoff)
	if err != nil {
		return 0, fmt.Errorf("recover stuck tickets: %w", err)
	}
	return tag.RowsAffected(), nil
}

func derefCategory(c *domain.Category) *string {
	if c == nil {
		return nil
	}
	s := string(*c)
	return &s
}

func derefPriority(p *domain.Priority) *string {
	if p == nil {
		return nil
	}
	s := string(*p)
	return &s
}

