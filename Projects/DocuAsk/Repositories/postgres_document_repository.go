package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"

	domain "docuask/Domain"
)

// PostgresDocumentRepository implements domain.DocumentRepository using pgxpool.
type PostgresDocumentRepository struct {
	pool *pgxpool.Pool
}

var _ domain.DocumentRepository = (*PostgresDocumentRepository)(nil)

// NewPostgresDocumentRepository creates a PostgreSQL-backed DocumentRepository.
func NewPostgresDocumentRepository(pool *pgxpool.Pool) *PostgresDocumentRepository {
	return &PostgresDocumentRepository{pool: pool}
}

func (r *PostgresDocumentRepository) FindActiveBySHA256(ctx context.Context, workspaceID, sha256 string) (*domain.Document, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, uploaded_by::text, filename, stored_path,
		       content_type, size_bytes, sha256, status, error, page_count, chunk_count,
		       claimed_at, created_at, updated_at
		FROM documents
		WHERE workspace_id = $1
		  AND sha256 = $2
		  AND status <> $3
		LIMIT 1
	`, workspaceID, sha256, string(domain.DocStatusFailed))

	doc, err := scanDocument(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find document by sha256: %w", err)
	}
	return &doc, nil
}

func (r *PostgresDocumentRepository) CreateDocument(ctx context.Context, doc domain.Document) (domain.Document, error) {
	row := r.pool.QueryRow(ctx, `
		INSERT INTO documents (
			workspace_id, uploaded_by, filename, stored_path,
			content_type, size_bytes, sha256, status
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (workspace_id, sha256) DO UPDATE
		SET uploaded_by = EXCLUDED.uploaded_by,
		    filename = EXCLUDED.filename,
		    stored_path = EXCLUDED.stored_path,
		    content_type = EXCLUDED.content_type,
		    size_bytes = EXCLUDED.size_bytes,
		    status = EXCLUDED.status,
		    error = NULL,
		    page_count = 0,
		    chunk_count = 0,
		    claimed_at = NULL,
		    updated_at = now()
		WHERE documents.status = $9
		RETURNING id::text, workspace_id::text, uploaded_by::text, filename, stored_path,
		          content_type, size_bytes, sha256, status, error, page_count, chunk_count,
		          claimed_at, created_at, updated_at
	`,
		doc.WorkspaceID,
		doc.UploadedBy,
		doc.Filename,
		doc.StoredPath,
		string(doc.ContentType),
		doc.SizeBytes,
		doc.SHA256,
		string(domain.DocStatusUploaded),
		string(domain.DocStatusFailed),
	)

	created, err := scanDocument(row)
	if err != nil {
		return domain.Document{}, fmt.Errorf("create document: %w", err)
	}
	return created, nil
}

func (r *PostgresDocumentRepository) ListDocuments(ctx context.Context, workspaceID string, filter domain.DocumentFilter) ([]domain.Document, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM documents WHERE workspace_id = $1`,
		workspaceID,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count documents: %w", err)
	}

	offset := (filter.Page - 1) * filter.Limit
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, uploaded_by::text, filename, stored_path,
		       content_type, size_bytes, sha256, status, error, page_count, chunk_count,
		       claimed_at, created_at, updated_at
		FROM documents
		WHERE workspace_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, workspaceID, filter.Limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()

	docs := []domain.Document{}
	for rows.Next() {
		doc, scanErr := scanDocument(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("scan document: %w", scanErr)
		}
		docs = append(docs, doc)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate documents: %w", err)
	}
	return docs, total, nil
}

func (r *PostgresDocumentRepository) GetDocument(ctx context.Context, workspaceID, documentID string) (domain.Document, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, uploaded_by::text, filename, stored_path,
		       content_type, size_bytes, sha256, status, error, page_count, chunk_count,
		       claimed_at, created_at, updated_at
		FROM documents
		WHERE id = $1 AND workspace_id = $2
	`, documentID, workspaceID)

	doc, err := scanDocument(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return domain.Document{}, domain.ErrDocumentNotFound
		}
		return domain.Document{}, fmt.Errorf("get document: %w", err)
	}
	return doc, nil
}

func (r *PostgresDocumentRepository) DeleteDocument(ctx context.Context, workspaceID, documentID string) (string, error) {
	var storedPath string
	err := r.pool.QueryRow(ctx, `
		DELETE FROM documents
		WHERE id = $1 AND workspace_id = $2
		RETURNING stored_path
	`, documentID, workspaceID).Scan(&storedPath)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return "", domain.ErrDocumentNotFound
		}
		return "", fmt.Errorf("delete document: %w", err)
	}
	return storedPath, nil
}

// ClaimNextDocument atomically claims the oldest uploaded document using FOR UPDATE SKIP LOCKED (FR-16).
func (r *PostgresDocumentRepository) ClaimNextDocument(ctx context.Context) (*domain.Document, error) {
	row := r.pool.QueryRow(ctx, `
		WITH next_doc AS (
			SELECT id
			FROM documents
			WHERE status = $1
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		UPDATE documents d
		SET status = $2,
		    claimed_at = now(),
		    updated_at = now()
		FROM next_doc nd
		WHERE d.id = nd.id
		RETURNING d.id::text, d.workspace_id::text, d.uploaded_by::text, d.filename, d.stored_path,
		          d.content_type, d.size_bytes, d.sha256, d.status, d.error, d.page_count, d.chunk_count,
		          d.claimed_at, d.created_at, d.updated_at
	`, string(domain.DocStatusUploaded), string(domain.DocStatusProcessing))

	doc, err := scanDocument(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim next document: %w", err)
	}
	return &doc, nil
}

func (r *PostgresDocumentRepository) MarkDocumentReady(ctx context.Context, documentID string, pageCount, chunkCount int) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE documents
		SET status = $1,
		    page_count = $2,
		    chunk_count = $3,
		    error = NULL,
		    updated_at = now()
		WHERE id = $4
	`, string(domain.DocStatusReady), pageCount, chunkCount, documentID)
	if err != nil {
		return fmt.Errorf("mark document ready: %w", err)
	}
	return nil
}

// SaveChunksAndMarkReady persists all chunks and marks the document ready in one transaction (FR-23).
func (r *PostgresDocumentRepository) SaveChunksAndMarkReady(
	ctx context.Context,
	documentID, workspaceID string,
	pageCount int,
	embedModel string,
	chunks []domain.TextChunk,
	vectors [][]float32,
) error {
	if len(chunks) != len(vectors) {
		return fmt.Errorf("chunk count (%d) != vector count (%d)", len(chunks), len(vectors))
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin save chunks tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Ensure idempotent replacement if a document was recovered and re-processed.
	if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE document_id = $1`, documentID); err != nil {
		return fmt.Errorf("clear existing chunks: %w", err)
	}

	for i, ch := range chunks {
		if _, err := tx.Exec(ctx, `
			INSERT INTO chunks (document_id, workspace_id, page, position, content, embedding, embed_model)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, documentID, workspaceID, ch.Page, ch.Position, ch.Content, pgvector.NewVector(vectors[i]), embedModel); err != nil {
			return fmt.Errorf("insert chunk %d: %w", i, err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE documents
		SET status = $1,
		    page_count = $2,
		    chunk_count = $3,
		    error = NULL,
		    updated_at = now()
		WHERE id = $4
	`, string(domain.DocStatusReady), pageCount, len(chunks), documentID); err != nil {
		return fmt.Errorf("mark document ready: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit save chunks tx: %w", err)
	}
	return nil
}

func (r *PostgresDocumentRepository) MarkDocumentFailed(ctx context.Context, documentID, errMsg string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE documents
		SET status = $1,
		    error = $2,
		    updated_at = now()
		WHERE id = $3
	`, string(domain.DocStatusFailed), errMsg, documentID)
	if err != nil {
		return fmt.Errorf("mark document failed: %w", err)
	}
	return nil
}

// RecoverStuckDocuments returns documents stuck in processing > staleAfter back to uploaded (FR-24).
func (r *PostgresDocumentRepository) RecoverStuckDocuments(ctx context.Context, staleAfter time.Duration) (int64, error) {
	cutoff := time.Now().Add(-staleAfter)
	tag, err := r.pool.Exec(ctx, `
		UPDATE documents
		SET status = $1,
		    claimed_at = NULL,
		    updated_at = now()
		WHERE status = $2
		  AND claimed_at IS NOT NULL
		  AND claimed_at < $3
	`, string(domain.DocStatusUploaded), string(domain.DocStatusProcessing), cutoff)
	if err != nil {
		return 0, fmt.Errorf("recover stuck documents: %w", err)
	}
	return tag.RowsAffected(), nil
}

type docRowScanner interface {
	Scan(dest ...any) error
}

func scanDocument(s docRowScanner) (domain.Document, error) {
	var d domain.Document
	var ctStr, statusStr string
	err := s.Scan(
		&d.ID,
		&d.WorkspaceID,
		&d.UploadedBy,
		&d.Filename,
		&d.StoredPath,
		&ctStr,
		&d.SizeBytes,
		&d.SHA256,
		&statusStr,
		&d.Error,
		&d.PageCount,
		&d.ChunkCount,
		&d.ClaimedAt,
		&d.CreatedAt,
		&d.UpdatedAt,
	)
	if err != nil {
		return domain.Document{}, err
	}
	d.ContentType = domain.ContentType(ctStr)
	d.Status = domain.DocumentStatus(statusStr)
	return d, nil
}

func isInvalidUUID(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}
