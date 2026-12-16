package repositories

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
)

// VectorChunk represents a stored text chunk and its similarity score.
type VectorChunk struct {
	ID         string
	DocumentID string
	Page       int
	Position   int
	Content    string
	Score      float64
}

// VectorStore provides pgvector storage and cosine similarity search scoped by workspace_id.
type VectorStore struct {
	pool *pgxpool.Pool
}

// NewVectorStore creates a VectorStore backed by pgxpool.
func NewVectorStore(pool *pgxpool.Pool) *VectorStore {
	return &VectorStore{pool: pool}
}

// InsertChunk stores a single chunk with its embedding vector.
func (s *VectorStore) InsertChunk(
	ctx context.Context,
	documentID, workspaceID string,
	page, position int,
	content, embedModel string,
	embedding []float32,
) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO chunks (document_id, workspace_id, page, position, content, embedding, embed_model)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id::text
	`, documentID, workspaceID, page, position, content, pgvector.NewVector(embedding), embedModel).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert chunk: %w", err)
	}
	return id, nil
}

// SearchNearest returns the top-k chunks in a workspace ordered by cosine similarity (1 - cosine distance).
func (s *VectorStore) SearchNearest(
	ctx context.Context,
	workspaceID, embedModel string,
	queryEmbedding []float32,
	k int,
) ([]VectorChunk, error) {
	if k <= 0 {
		k = 5
	}
	rows, err := s.pool.Query(ctx, `
		SELECT
			id::text,
			document_id::text,
			page,
			position,
			content,
			1 - (embedding <=> $1) AS score
		FROM chunks
		WHERE workspace_id = $2
		  AND embed_model = $3
		ORDER BY embedding <=> $1
		LIMIT $4
	`, pgvector.NewVector(queryEmbedding), workspaceID, embedModel, k)
	if err != nil {
		return nil, fmt.Errorf("search nearest chunks: %w", err)
	}
	defer rows.Close()

	var results []VectorChunk
	for rows.Next() {
		var c VectorChunk
		if err := rows.Scan(&c.ID, &c.DocumentID, &c.Page, &c.Position, &c.Content, &c.Score); err != nil {
			return nil, fmt.Errorf("scan chunk: %w", err)
		}
		results = append(results, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate chunks: %w", err)
	}
	return results, nil
}
