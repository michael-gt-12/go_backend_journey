package domain

import (
	"context"
	"errors"
	"time"
)

// ContentType represents the supported uploaded document formats.
type ContentType string

const (
	ContentTypeTXT  ContentType = "txt"
	ContentTypePDF  ContentType = "pdf"
	ContentTypeDOCX ContentType = "docx"
)

// DocumentStatus represents the ingestion lifecycle state of a document.
type DocumentStatus string

const (
	DocStatusUploaded   DocumentStatus = "uploaded"
	DocStatusProcessing DocumentStatus = "processing"
	DocStatusReady      DocumentStatus = "ready"
	DocStatusFailed     DocumentStatus = "failed"
)

var (
	ErrDocumentNotFound      = errors.New("document not found")
	ErrUnsupportedMediaType  = errors.New("unsupported file type")
	ErrInvalidDocumentInput  = errors.New("invalid document input")
	ErrNoExtractableText     = errors.New("no extractable text (scanned PDF? OCR is not supported)")
	ErrGarbledExtractedText  = errors.New("extracted text is garbled or corrupted")
)

// Document represents an uploaded file and its ingestion state.
type Document struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspace_id"`
	UploadedBy  string         `json:"uploaded_by"`
	Filename    string         `json:"filename"`
	StoredPath  string         `json:"-"`
	ContentType ContentType    `json:"content_type"`
	SizeBytes   int64          `json:"size_bytes"`
	SHA256      string         `json:"sha256"`
	Status      DocumentStatus `json:"status"`
	Error       *string        `json:"error,omitempty"`
	PageCount   int            `json:"page_count"`
	ChunkCount  int            `json:"chunk_count"`
	ClaimedAt   *time.Time     `json:"claimed_at,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// DocumentUploadResult reports whether an upload created a new document or matched an existing SHA-256.
type DocumentUploadResult struct {
	Document  Document
	Duplicate bool
}

// DocumentFilter specifies pagination for GET /documents.
type DocumentFilter struct {
	Page  int
	Limit int
}

// ExtractedPage holds text extracted from a single 1-based page.
type ExtractedPage struct {
	Page int
	Text string
}

// TextChunk holds a chunked slice of document text ready for embedding.
type TextChunk struct {
	Page     int
	Position int
	Content  string
}

// ObjectStore abstracts binary file storage (Cloudinary or local disk for tests/CI).
type ObjectStore interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

// TextExtractor extracts per-page text from txt, pdf, or docx bytes.
type TextExtractor interface {
	ExtractPages(contentType ContentType, data []byte) ([]ExtractedPage, error)
}

// TextChunker splits extracted pages into overlapping rune-bounded chunks.
type TextChunker interface {
	ChunkPages(pages []ExtractedPage) []TextChunk
}

// DocumentRepository defines persistence operations for documents and ingestion jobs.
type DocumentRepository interface {
	FindActiveBySHA256(ctx context.Context, workspaceID, sha256 string) (*Document, error)
	CreateDocument(ctx context.Context, doc Document) (Document, error)
	ListDocuments(ctx context.Context, workspaceID string, filter DocumentFilter) ([]Document, int64, error)
	GetDocument(ctx context.Context, workspaceID, documentID string) (Document, error)
	DeleteDocument(ctx context.Context, workspaceID, documentID string) (storedPath string, err error)
	ClaimNextDocument(ctx context.Context) (*Document, error)
	MarkDocumentReady(ctx context.Context, documentID string, pageCount, chunkCount int) error
	MarkDocumentFailed(ctx context.Context, documentID, errMsg string) error
	RecoverStuckDocuments(ctx context.Context, staleAfter time.Duration) (int64, error)
}
