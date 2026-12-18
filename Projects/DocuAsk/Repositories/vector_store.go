package repositories

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"

	domain "docuask/Domain"
)

var _ domain.SearchRepository = (*VectorStore)(nil)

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

// CheckEmbeddingDimension verifies at startup that chunks.embedding vector(N) matches expectedDim (FR-31).
func (s *VectorStore) CheckEmbeddingDimension(ctx context.Context, expectedDim int) error {
	var colType string
	err := s.pool.QueryRow(ctx, `
		SELECT format_type(a.atttypid, a.atttypmod)
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema()
		  AND c.relname = 'chunks'
		  AND a.attname = 'embedding'
		  AND NOT a.attisdropped
	`).Scan(&colType)
	if err != nil {
		return fmt.Errorf("inspect chunks.embedding dimension: %w", err)
	}

	// Expected format: "vector(768)"
	trimmed := strings.TrimSpace(colType)
	if !strings.HasPrefix(trimmed, "vector(") || !strings.HasSuffix(trimmed, ")") {
		return fmt.Errorf("unexpected chunks.embedding column type %q", colType)
	}
	numStr := strings.TrimSuffix(strings.TrimPrefix(trimmed, "vector("), ")")
	colDim, err := strconv.Atoi(numStr)
	if err != nil {
		return fmt.Errorf("parse chunks.embedding dimension from %q: %w", colType, err)
	}
	if colDim != expectedDim {
		return fmt.Errorf("embedding dimension mismatch: embedder=%d, database=%d", expectedDim, colDim)
	}
	return nil
}

// SearchChunks performs workspace-scoped cosine similarity search across ready documents (FR-32 to FR-35).
func (s *VectorStore) SearchChunks(
	ctx context.Context,
	workspaceID, embedModel string,
	queryEmbedding []float32,
	k int,
	minScore float64,
) ([]domain.SearchResult, error) {
	if k <= 0 {
		k = 5
	}
	rows, err := s.pool.Query(ctx, `
		SELECT
			c.id::text,
			c.document_id::text,
			d.filename,
			c.page,
			c.position,
			1 - (c.embedding <=> $1) AS score,
			c.content
		FROM chunks c
		JOIN documents d ON d.id = c.document_id
		WHERE c.workspace_id = $2
		  AND d.workspace_id = $2
		  AND d.status = $3
		  AND c.embed_model = $4
		  AND (1 - (c.embedding <=> $1)) >= $5
		ORDER BY c.embedding <=> $1
		LIMIT $6
	`, pgvector.NewVector(queryEmbedding), workspaceID, string(domain.DocStatusReady), embedModel, minScore, k)
	if err != nil {
		return nil, fmt.Errorf("search chunks: %w", err)
	}
	defer rows.Close()

	results := []domain.SearchResult{}
	for rows.Next() {
		var r domain.SearchResult
		if err := rows.Scan(&r.ChunkID, &r.DocumentID, &r.DocumentName, &r.Page, &r.Position, &r.Score, &r.Text); err != nil {
			return nil, fmt.Errorf("scan search result: %w", err)
		}
		results = append(results, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate search results: %w", err)
	}
	return results, nil
}
