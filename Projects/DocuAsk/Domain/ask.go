package domain

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	RefusalAnswer     = "I could not find this in the documents."
	WarningUngrounded = "ungrounded"
)

var (
	ErrInvalidAskInput      = errors.New("invalid ask input")
	ErrConversationNotFound = errors.New("conversation not found")
	ErrInvalidLLMOutput     = errors.New("invalid llm output")
)

// AskInput represents the request payload for POST /ask and POST /ask/stream (FR-38).
type AskInput struct {
	Question       string `json:"question"`
	ConversationID string `json:"conversation_id,omitempty"`
}

// Citation points to a retrieved document chunk that supports an answer (FR-43).
type Citation struct {
	ChunkID      string `json:"chunk_id"`
	DocumentID   string `json:"document_id"`
	DocumentName string `json:"document_name"`
	Page         int    `json:"page"`
	Snippet      string `json:"snippet"`
}

// AskResponse is the JSON response returned by POST /ask (FR-43).
type AskResponse struct {
	Answer         string     `json:"answer"`
	Citations      []Citation `json:"citations"`
	Warning        *string    `json:"warning"`
	ConversationID string     `json:"conversation_id"`
}

// AskModelOutput is the strict JSON structure expected from the LLM (FR-41).
type AskModelOutput struct {
	Answer string `json:"answer"`
	Cited  []int  `json:"cited"`
}

// Validate enforces non-empty answer in AskModelOutput.
func (o AskModelOutput) Validate() error {
	if strings.TrimSpace(o.Answer) == "" {
		return errors.New("answer must not be empty")
	}
	return nil
}

// RewriteModelOutput is the JSON structure expected from the query-rewrite LLM call (FR-51).
type RewriteModelOutput struct {
	StandaloneQuestion string `json:"standalone_question"`
}

// RetrievedChunkRecord records a retrieved chunk ID and score for message persistence (FR-44).
type RetrievedChunkRecord struct {
	ChunkID string  `json:"chunk_id"`
	Score   float64 `json:"score"`
}

// Conversation represents a user's Q&A thread (FR-50).
type Conversation struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

// Message represents a single user or assistant turn in a conversation (FR-44, FR-50).
type Message struct {
	ID                 string     `json:"id"`
	ConversationID     string     `json:"conversation_id"`
	Role               string     `json:"role"`
	Content            string     `json:"content"`
	StandaloneQuestion *string    `json:"standalone_question,omitempty"`
	Citations          []Citation `json:"citations,omitempty"`
	Warning            *string    `json:"warning,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

// ConversationDetail pairs a Conversation with its ordered messages (FR-50).
type ConversationDetail struct {
	Conversation
	Messages []Message `json:"messages"`
}

// ConversationFilter specifies pagination for GET /conversations (FR-50).
type ConversationFilter struct {
	Page  int
	Limit int
}

// SaveAskExchangeParams holds all fields persisted for a user/assistant message pair (FR-44).
type SaveAskExchangeParams struct {
	ConversationID     string
	Question           string
	StandaloneQuestion *string
	Answer             string
	Retrieved          []RetrievedChunkRecord
	Citations          []Citation
	Warning            *string
	PromptVersion      string
	LLMModel           string
	EmbedModel         string
	RetrievalMS        int
	LLMMS              int
}

// ConversationRepository persists conversations and RAG message exchanges.
type ConversationRepository interface {
	EnsureConversation(ctx context.Context, userID, conversationID, title string) (string, error)
	SaveAskExchange(ctx context.Context, params SaveAskExchangeParams) (assistantMessageID string, err error)
	ListConversations(ctx context.Context, userID string, filter ConversationFilter) ([]Conversation, int64, error)
	GetConversation(ctx context.Context, userID, conversationID string) (ConversationDetail, error)
	GetRecentMessages(ctx context.Context, userID, conversationID string, limit int) ([]Message, error)
}
