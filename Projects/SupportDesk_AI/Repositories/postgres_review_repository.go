package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	domain "supportdesk_ai/Domain"
)

var _ domain.ReviewRepository = (*PostgresTicketRepository)(nil)

func (r *PostgresTicketRepository) ListTickets(ctx context.Context, filter domain.TicketFilter) ([]domain.TicketWithTriage, int64, error) {
	var statusArg, catArg, prioArg *string
	if filter.Status != nil {
		s := string(*filter.Status)
		statusArg = &s
	}
	if filter.Category != nil {
		c := string(*filter.Category)
		catArg = &c
	}
	if filter.Priority != nil {
		p := string(*filter.Priority)
		prioArg = &p
	}

	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM tickets t
		LEFT JOIN LATERAL (
			SELECT category, priority
			FROM triage_results
			WHERE ticket_id = t.id
			ORDER BY created_at DESC
			LIMIT 1
		) tr ON true
		WHERE ($1::text IS NULL OR t.status = $1)
		  AND ($2::text IS NULL OR tr.category = $2)
		  AND ($3::text IS NULL OR tr.priority = $3)
	`, statusArg, catArg, prioArg).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count tickets: %w", err)
	}

	offset := (filter.Page - 1) * filter.Limit
	rows, err := r.pool.Query(ctx, `
		SELECT
			t.id::text, t.subject, t.body, t.customer_email, t.status, t.attempts,
			t.claimed_at, t.created_at, t.updated_at,
			tr.id::text, tr.category, tr.priority, tr.summary, tr.suggested_reply,
			tr.confidence, tr.prompt_version, tr.model, tr.latency_ms,
			tr.final_category, tr.final_priority, tr.final_reply,
			tr.review_action, tr.reviewed_by::text, tr.reviewed_at, tr.created_at
		FROM tickets t
		LEFT JOIN LATERAL (
			SELECT *
			FROM triage_results
			WHERE ticket_id = t.id
			ORDER BY created_at DESC
			LIMIT 1
		) tr ON true
		WHERE ($1::text IS NULL OR t.status = $1)
		  AND ($2::text IS NULL OR tr.category = $2)
		  AND ($3::text IS NULL OR tr.priority = $3)
		ORDER BY t.created_at DESC
		LIMIT $4 OFFSET $5
	`, statusArg, catArg, prioArg, filter.Limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list tickets: %w", err)
	}
	defer rows.Close()

	items := []domain.TicketWithTriage{}
	for rows.Next() {
		item, scanErr := scanTicketWithTriage(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("scan ticket: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate tickets: %w", err)
	}

	return items, total, nil
}

func (r *PostgresTicketRepository) GetTicketWithTriage(ctx context.Context, ticketID string) (domain.TicketWithTriage, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT
			t.id::text, t.subject, t.body, t.customer_email, t.status, t.attempts,
			t.claimed_at, t.created_at, t.updated_at,
			tr.id::text, tr.category, tr.priority, tr.summary, tr.suggested_reply,
			tr.confidence, tr.prompt_version, tr.model, tr.latency_ms,
			tr.final_category, tr.final_priority, tr.final_reply,
			tr.review_action, tr.reviewed_by::text, tr.reviewed_at, tr.created_at
		FROM tickets t
		LEFT JOIN LATERAL (
			SELECT *
			FROM triage_results
			WHERE ticket_id = t.id
			ORDER BY created_at DESC
			LIMIT 1
		) tr ON true
		WHERE t.id = $1
	`, ticketID)

	item, err := scanTicketWithTriage(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
			return domain.TicketWithTriage{}, domain.ErrTicketNotFound
		}
		return domain.TicketWithTriage{}, fmt.Errorf("get ticket: %w", err)
	}
	return item, nil
}

func (r *PostgresTicketRepository) ReviewTicket(
	ctx context.Context,
	ticketID, reviewerID string,
	input domain.ReviewTicketInput,
	reviewedAt time.Time,
) (domain.TicketWithTriage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.TicketWithTriage{}, fmt.Errorf("begin review tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var statusStr string
	err = tx.QueryRow(ctx, `SELECT status FROM tickets WHERE id = $1 FOR UPDATE`, ticketID).Scan(&statusStr)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
			return domain.TicketWithTriage{}, domain.ErrTicketNotFound
		}
		return domain.TicketWithTriage{}, fmt.Errorf("lock ticket for review: %w", err)
	}

	status := domain.TicketStatus(statusStr)
	if status == domain.StatusReceived || status == domain.StatusProcessing {
		return domain.TicketWithTriage{}, domain.ErrTicketNotReviewable
	}

	var trID string
	var modelCat, modelPrio, modelReply *string
	err = tx.QueryRow(ctx, `
		SELECT id::text, category, priority, suggested_reply
		FROM triage_results
		WHERE ticket_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, ticketID).Scan(&trID, &modelCat, &modelPrio, &modelReply)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// needs_human ticket has no model result; require edit with all final fields (FR-27).
		if input.Action != domain.ReviewActionEdit || input.Category == nil || input.Priority == nil || input.Reply == nil {
			return domain.TicketWithTriage{}, fmt.Errorf("%w: needs_human tickets require action=edit with category, priority, and reply", domain.ErrInvalidReviewInput)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO triage_results (
				ticket_id, final_category, final_priority, final_reply,
				review_action, reviewed_by, reviewed_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, ticketID, string(*input.Category), string(*input.Priority), *input.Reply, input.Action, reviewerID, reviewedAt)
		if err != nil {
			return domain.TicketWithTriage{}, fmt.Errorf("insert human review result: %w", err)
		}

	case err != nil:
		return domain.TicketWithTriage{}, fmt.Errorf("load latest triage result: %w", err)

	default:
		finalCat := modelCat
		finalPrio := modelPrio
		finalReply := modelReply
		if input.Action == domain.ReviewActionEdit {
			if input.Category != nil {
				s := string(*input.Category)
				finalCat = &s
			}
			if input.Priority != nil {
				s := string(*input.Priority)
				finalPrio = &s
			}
			if input.Reply != nil {
				finalReply = input.Reply
			}
		}

		_, err = tx.Exec(ctx, `
			UPDATE triage_results
			SET final_category = $1,
			    final_priority = $2,
			    final_reply = $3,
			    review_action = $4,
			    reviewed_by = $5,
			    reviewed_at = $6
			WHERE id = $7
		`, finalCat, finalPrio, finalReply, input.Action, reviewerID, reviewedAt, trID)
		if err != nil {
			return domain.TicketWithTriage{}, fmt.Errorf("update triage review fields: %w", err)
		}
	}

	if _, err = tx.Exec(ctx,
		`UPDATE tickets SET status = $1, updated_at = now() WHERE id = $2`,
		string(domain.StatusReviewed), ticketID,
	); err != nil {
		return domain.TicketWithTriage{}, fmt.Errorf("mark ticket reviewed: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.TicketWithTriage{}, fmt.Errorf("commit review tx: %w", err)
	}

	return r.GetTicketWithTriage(ctx, ticketID)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTicketWithTriage(s rowScanner) (domain.TicketWithTriage, error) {
	var item domain.TicketWithTriage
	var statusStr string
	var trID, trCat, trPrio, trSummary, trReply, trPromptVer, trModel *string
	var trConf *float64
	var trLatency *int
	var trFinalCat, trFinalPrio, trFinalReply, trAction, trReviewedBy *string
	var trReviewedAt, trCreatedAt *time.Time

	err := s.Scan(
		&item.ID, &item.Subject, &item.Body, &item.CustomerEmail, &statusStr, &item.Attempts,
		&item.ClaimedAt, &item.CreatedAt, &item.UpdatedAt,
		&trID, &trCat, &trPrio, &trSummary, &trReply,
		&trConf, &trPromptVer, &trModel, &trLatency,
		&trFinalCat, &trFinalPrio, &trFinalReply,
		&trAction, &trReviewedBy, &trReviewedAt, &trCreatedAt,
	)
	if err != nil {
		return domain.TicketWithTriage{}, err
	}
	item.Status = domain.TicketStatus(statusStr)

	if trID != nil {
		res := &domain.TriageResult{
			ID:             *trID,
			TicketID:       item.ID,
			Summary:        trSummary,
			SuggestedReply: trReply,
			Confidence:     trConf,
			PromptVersion:  trPromptVer,
			Model:          trModel,
			LatencyMS:      trLatency,
			FinalReply:     trFinalReply,
			ReviewAction:   trAction,
			ReviewedBy:     trReviewedBy,
			ReviewedAt:     trReviewedAt,
		}
		if trCat != nil {
			c := domain.Category(*trCat)
			res.Category = &c
		}
		if trPrio != nil {
			p := domain.Priority(*trPrio)
			res.Priority = &p
		}
		if trFinalCat != nil {
			c := domain.Category(*trFinalCat)
			res.FinalCategory = &c
		}
		if trFinalPrio != nil {
			p := domain.Priority(*trFinalPrio)
			res.FinalPriority = &p
		}
		if trCreatedAt != nil {
			res.CreatedAt = *trCreatedAt
		}
		item.Triage = res
	}

	return item, nil
}

func isInvalidUUIDError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}
