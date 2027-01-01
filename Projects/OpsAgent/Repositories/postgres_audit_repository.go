package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	domain "opsagent/Domain"
)

// PostgresAuditRepository appends and queries immutable audit_log rows (FR-30 to FR-32).
type PostgresAuditRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresAuditRepository constructs a PostgresAuditRepository.
func NewPostgresAuditRepository(pool *pgxpool.Pool) *PostgresAuditRepository {
	return &PostgresAuditRepository{pool: pool}
}

func (r *PostgresAuditRepository) Record(ctx context.Context, entry domain.AuditEntry) error {
	details := entry.Details
	if len(details) == 0 {
		details = json.RawMessage(`{}`)
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO audit_log (user_id, request_id, conversation_id, event, details)
		VALUES ($1, $2, $3, $4, $5)
	`, entry.UserID, entry.RequestID, entry.ConversationID, entry.Event, details)
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

func (r *PostgresAuditRepository) List(ctx context.Context, requestID, conversationID string) ([]domain.AuditEntry, error) {
	var conds []string
	var args []any

	if strings.TrimSpace(requestID) != "" {
		args = append(args, strings.TrimSpace(requestID))
		conds = append(conds, fmt.Sprintf("request_id = $%d", len(args)))
	}
	if strings.TrimSpace(conversationID) != "" {
		args = append(args, strings.TrimSpace(conversationID))
		conds = append(conds, fmt.Sprintf("conversation_id = $%d", len(args)))
	}

	query := `SELECT id, at, user_id, request_id, conversation_id, event, details FROM audit_log`
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY at ASC, id ASC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		if isInvalidUUIDErr(err) {
			return []domain.AuditEntry{}, nil
		}
		return nil, fmt.Errorf("query audit log: %w", err)
	}
	defer rows.Close()

	var out []domain.AuditEntry
	for rows.Next() {
		var e domain.AuditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.UserID, &e.RequestID, &e.ConversationID, &e.Event, &e.Details); err != nil {
			return nil, fmt.Errorf("scan audit log: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate audit log: %w", err)
	}
	if out == nil {
		out = []domain.AuditEntry{}
	}
	return out, nil
}
