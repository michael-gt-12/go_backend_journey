package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "docuask/Domain"
)

// PostgresConversationRepository persists conversations and RAG message exchanges.
type PostgresConversationRepository struct {
	pool *pgxpool.Pool
}

var _ domain.ConversationRepository = (*PostgresConversationRepository)(nil)

// NewPostgresConversationRepository creates a PostgreSQL-backed ConversationRepository.
func NewPostgresConversationRepository(pool *pgxpool.Pool) *PostgresConversationRepository {
	return &PostgresConversationRepository{pool: pool}
}

func (r *PostgresConversationRepository) EnsureConversation(ctx context.Context, userID, conversationID, title string) (string, error) {
	conversationID = strings.TrimSpace(conversationID)
	if conversationID == "" {
		shortTitle := truncateRunes(strings.TrimSpace(title), 80)
		var id string
		err := r.pool.QueryRow(ctx, `
			INSERT INTO conversations (user_id, title)
			VALUES ($1, $2)
			RETURNING id::text
		`, userID, shortTitle).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("create conversation: %w", err)
		}
		return id, nil
	}

	var existingID string
	err := r.pool.QueryRow(ctx, `
		SELECT id::text
		FROM conversations
		WHERE id = $1 AND user_id = $2
	`, conversationID, userID).Scan(&existingID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return "", domain.ErrConversationNotFound
		}
		return "", fmt.Errorf("lookup conversation: %w", err)
	}
	return existingID, nil
}

func (r *PostgresConversationRepository) SaveAskExchange(ctx context.Context, params domain.SaveAskExchangeParams) (string, error) {
	retrievedJSON, err := json.Marshal(params.Retrieved)
	if err != nil {
		return "", fmt.Errorf("marshal retrieved chunks: %w", err)
	}
	citationsJSON, err := json.Marshal(params.Citations)
	if err != nil {
		return "", fmt.Errorf("marshal citations: %w", err)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin save ask exchange tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Save user question message.
	if _, err := tx.Exec(ctx, `
		INSERT INTO messages (conversation_id, role, content, standalone_question)
		VALUES ($1, 'user', $2, $3)
	`, params.ConversationID, params.Question, params.StandaloneQuestion); err != nil {
		return "", fmt.Errorf("insert user message: %w", err)
	}

	// Save assistant answer + retrieved chunks + citations + latencies (FR-44).
	var assistantMsgID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO messages (
			conversation_id, role, content, retrieved, citations, warning,
			prompt_version, llm_model, embed_model, retrieval_ms, llm_ms
		)
		VALUES ($1, 'assistant', $2, $3::jsonb, $4::jsonb, $5, $6, $7, $8, $9, $10)
		RETURNING id::text
	`,
		params.ConversationID,
		params.Answer,
		string(retrievedJSON),
		string(citationsJSON),
		params.Warning,
		params.PromptVersion,
		params.LLMModel,
		params.EmbedModel,
		params.RetrievalMS,
		params.LLMMS,
	).Scan(&assistantMsgID); err != nil {
		return "", fmt.Errorf("insert assistant message: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit save ask exchange tx: %w", err)
	}
	return assistantMsgID, nil
}

func (r *PostgresConversationRepository) ListConversations(ctx context.Context, userID string, filter domain.ConversationFilter) ([]domain.Conversation, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM conversations WHERE user_id = $1`,
		userID,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count conversations: %w", err)
	}

	offset := (filter.Page - 1) * filter.Limit
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, user_id::text, title, created_at
		FROM conversations
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, userID, filter.Limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list conversations: %w", err)
	}
	defer rows.Close()

	convs := []domain.Conversation{}
	for rows.Next() {
		var c domain.Conversation
		if err := rows.Scan(&c.ID, &c.UserID, &c.Title, &c.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan conversation: %w", err)
		}
		convs = append(convs, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate conversations: %w", err)
	}
	return convs, total, nil
}

func (r *PostgresConversationRepository) GetConversation(ctx context.Context, userID, conversationID string) (domain.ConversationDetail, error) {
	var conv domain.Conversation
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text, title, created_at
		FROM conversations
		WHERE id = $1 AND user_id = $2
	`, conversationID, userID).Scan(&conv.ID, &conv.UserID, &conv.Title, &conv.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return domain.ConversationDetail{}, domain.ErrConversationNotFound
		}
		return domain.ConversationDetail{}, fmt.Errorf("get conversation: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id::text, conversation_id::text, role, content, standalone_question, citations, warning, created_at
		FROM messages
		WHERE conversation_id = $1
		ORDER BY created_at ASC
	`, conversationID)
	if err != nil {
		return domain.ConversationDetail{}, fmt.Errorf("list conversation messages: %w", err)
	}
	defer rows.Close()

	msgs := []domain.Message{}
	for rows.Next() {
		var m domain.Message
		var citationsRaw []byte
		if err := rows.Scan(
			&m.ID, &m.ConversationID, &m.Role, &m.Content,
			&m.StandaloneQuestion, &citationsRaw, &m.Warning, &m.CreatedAt,
		); err != nil {
			return domain.ConversationDetail{}, fmt.Errorf("scan message: %w", err)
		}
		if len(citationsRaw) > 0 {
			_ = json.Unmarshal(citationsRaw, &m.Citations)
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		return domain.ConversationDetail{}, fmt.Errorf("iterate messages: %w", err)
	}

	return domain.ConversationDetail{
		Conversation: conv,
		Messages:     msgs,
	}, nil
}

func (r *PostgresConversationRepository) GetRecentMessages(ctx context.Context, userID, conversationID string, limit int) ([]domain.Message, error) {
	if limit <= 0 {
		return nil, nil
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id::text, conversation_id::text, role, content, standalone_question, warning, created_at
		FROM (
			SELECT m.id, m.conversation_id, m.role, m.content, m.standalone_question, m.warning, m.created_at
			FROM messages m
			JOIN conversations c ON c.id = m.conversation_id
			WHERE m.conversation_id = $1
			  AND c.user_id = $2
			ORDER BY m.created_at DESC
			LIMIT $3
		) recent
		ORDER BY created_at ASC
	`, conversationID, userID, limit)
	if err != nil {
		if isInvalidUUID(err) {
			return nil, domain.ErrConversationNotFound
		}
		return nil, fmt.Errorf("get recent messages: %w", err)
	}
	defer rows.Close()

	var msgs []domain.Message
	for rows.Next() {
		var m domain.Message
		if err := rows.Scan(
			&m.ID, &m.ConversationID, &m.Role, &m.Content,
			&m.StandaloneQuestion, &m.Warning, &m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan recent message: %w", err)
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recent messages: %w", err)
	}
	return msgs, nil
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
