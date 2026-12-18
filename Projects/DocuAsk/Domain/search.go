package domain

import (
	"context"
	"errors"
)

var ErrInvalidSearchQuery = errors.New("invalid search query")

// SearchFilter configures semantic chunk retrieval (FR-33, FR-36).
type SearchFilter struct {
	Query    string
	K        int
	MinScore float64
}

// SearchResult represents one matching chunk returned by GET /search (FR-34).
type SearchResult struct {
	ChunkID      string  `json:"chunk_id"`
	DocumentID   string  `json:"document_id"`
	DocumentName string  `json:"document_name"`
	Page         int     `json:"page"`
	Position     int     `json:"position"`
	Score        float64 `json:"score"`
	Text         string  `json:"text"`
}

// SearchRepository performs workspace-scoped vector similarity search (FR-35).
type SearchRepository interface {
	SearchChunks(
		ctx context.Context,
		workspaceID, embedModel string,
		queryEmbedding []float32,
		k int,
		minScore float64,
	) ([]SearchResult, error)
}
