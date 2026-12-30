package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "opsagent/Domain"
)

// PostgresConversationRepository persists conversations, messages, and tool_calls.
type PostgresConversationRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresConversationRepository constructs a PostgresConversationRepository.
func NewPostgresConversationRepository(pool *pgxpool.Pool) *PostgresConversationRepository {
	return &PostgresConversationRepository{pool: pool}
}

func (r *PostgresConversationRepository) CreateConversation(ctx context.Context, userID string) (domain.Conversation, error) {
	var conv domain.Conversation
	err := r.pool.QueryRow(ctx, `
		INSERT INTO conversations (user_id)
		VALUES ($1)
		RETURNING id, user_id, created_at
	`, userID).Scan(&conv.ID, &conv.UserID, &conv.CreatedAt)
	if err != nil {
		return domain.Conversation{}, fmt.Errorf("create conversation: %w", err)
	}
	return conv, nil
}

func (r *PostgresConversationRepository) GetConversationByIDForUser(ctx context.Context, conversationID, userID string) (domain.ConversationDetail, error) {
	var detail domain.ConversationDetail
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, created_at
		FROM conversations
		WHERE id = $1 AND user_id = $2
	`, conversationID, userID).Scan(&detail.ID, &detail.UserID, &detail.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDErr(err) {
			return domain.ConversationDetail{}, domain.ErrNotFound
		}
		return domain.ConversationDetail{}, fmt.Errorf("get conversation: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, conversation_id, role, content, created_at
		FROM messages
		WHERE conversation_id = $1
		ORDER BY created_at ASC, id ASC
	`, conversationID)
	if err != nil {
		return domain.ConversationDetail{}, fmt.Errorf("query messages: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var m domain.SavedMessage
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.CreatedAt); err != nil {
			return domain.ConversationDetail{}, fmt.Errorf("scan message: %w", err)
		}
		detail.Messages = append(detail.Messages, m)
	}
	if err := rows.Err(); err != nil {
		return domain.ConversationDetail{}, fmt.Errorf("iterate messages: %w", err)
	}
	if detail.Messages == nil {
		detail.Messages = []domain.SavedMessage{}
	}
	return detail, nil
}

func (r *PostgresConversationRepository) AddMessage(ctx context.Context, conversationID, role, content string) (domain.SavedMessage, error) {
	var m domain.SavedMessage
	err := r.pool.QueryRow(ctx, `
		INSERT INTO messages (conversation_id, role, content)
		VALUES ($1, $2, $3)
		RETURNING id, conversation_id, role, content, created_at
	`, conversationID, role, content).Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.CreatedAt)
	if err != nil {
		return domain.SavedMessage{}, fmt.Errorf("add message: %w", err)
	}
	return m, nil
}

func (r *PostgresConversationRepository) GetRecentMessages(ctx context.Context, conversationID string, limit int) ([]domain.SavedMessage, error) {
	if limit <= 0 {
		return []domain.SavedMessage{}, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, conversation_id, role, content, created_at
		FROM messages
		WHERE conversation_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2
	`, conversationID, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent messages: %w", err)
	}
	defer rows.Close()

	var msgs []domain.SavedMessage
	for rows.Next() {
		var m domain.SavedMessage
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan recent message: %w", err)
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recent messages: %w", err)
	}
	slices.Reverse(msgs)
	return msgs, nil
}

func (r *PostgresConversationRepository) SaveToolCall(ctx context.Context, tc domain.SavedToolCall) error {
	args := tc.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	res := tc.Result
	if len(res) == 0 {
		res = json.RawMessage(`{}`)
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO tool_calls (conversation_id, request_id, step, name, arguments, result, status, duration_ms)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, tc.ConversationID, tc.RequestID, tc.Step, tc.Name, args, res, tc.Status, tc.DurationMS)
	if err != nil {
		return fmt.Errorf("save tool call: %w", err)
	}
	return nil
}

func isInvalidUUIDErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}
