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

func (r *PostgresConversationRepository) SaveAskExchange(ctx context.Context, params domain.SaveAskExchangeParams) error {
	retrievedJSON, err := json.Marshal(params.Retrieved)
	if err != nil {
		return fmt.Errorf("marshal retrieved chunks: %w", err)
	}
	citationsJSON, err := json.Marshal(params.Citations)
	if err != nil {
		return fmt.Errorf("marshal citations: %w", err)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin save ask exchange tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Save user question message.
	if _, err := tx.Exec(ctx, `
		INSERT INTO messages (conversation_id, role, content, standalone_question)
		VALUES ($1, 'user', $2, $3)
	`, params.ConversationID, params.Question, params.StandaloneQuestion); err != nil {
		return fmt.Errorf("insert user message: %w", err)
	}

	// Save assistant answer + retrieved chunks + citations + latencies (FR-44).
	if _, err := tx.Exec(ctx, `
		INSERT INTO messages (
			conversation_id, role, content, retrieved, citations, warning,
			prompt_version, llm_model, embed_model, retrieval_ms, llm_ms
		)
		VALUES ($1, 'assistant', $2, $3::jsonb, $4::jsonb, $5, $6, $7, $8, $9, $10)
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
	); err != nil {
		return fmt.Errorf("insert assistant message: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit save ask exchange tx: %w", err)
	}
	return nil
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
