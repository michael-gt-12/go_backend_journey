package workers

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
)

type memoryIngestRepo struct {
	mu     sync.Mutex
	order  []string
	docs   map[string]*domain.Document
	chunks map[string][]domain.TextChunk
}

func newMemoryIngestRepo(docs ...domain.Document) *memoryIngestRepo {
	r := &memoryIngestRepo{
		docs:   make(map[string]*domain.Document, len(docs)),
		chunks: make(map[string][]domain.TextChunk),
	}
	for i := range docs {
		d := docs[i]
		r.order = append(r.order, d.ID)
		r.docs[d.ID] = &d
	}
	return r
}

func (r *memoryIngestRepo) FindActiveBySHA256(_ context.Context, _, _ string) (*domain.Document, error) {
	return nil, nil
}
func (r *memoryIngestRepo) CreateDocument(_ context.Context, doc domain.Document) (domain.Document, error) {
	return doc, nil
}
func (r *memoryIngestRepo) ListDocuments(_ context.Context, _ string, _ domain.DocumentFilter) ([]domain.Document, int64, error) {
	return nil, 0, nil
}
func (r *memoryIngestRepo) GetDocument(_ context.Context, _, _ string) (domain.Document, error) {
	return domain.Document{}, nil
}
func (r *memoryIngestRepo) DeleteDocument(_ context.Context, _, _ string) (string, error) {
	return "", nil
}

func (r *memoryIngestRepo) ClaimNextDocument(_ context.Context) (*domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range r.order {
		d := r.docs[id]
		if d.Status == domain.DocStatusUploaded {
			now := time.Now()
			d.Status = domain.DocStatusProcessing
			d.ClaimedAt = &now
			cp := *d
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memoryIngestRepo) MarkDocumentReady(_ context.Context, documentID string, pageCount, chunkCount int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.docs[documentID]
	d.Status = domain.DocStatusReady
	d.PageCount = pageCount
	d.ChunkCount = chunkCount
	return nil
}

func (r *memoryIngestRepo) SaveChunksAndMarkReady(
	_ context.Context,
	documentID, _ string,
	pageCount int,
	_ string,
	chunks []domain.TextChunk,
	_ [][]float32,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chunks[documentID] = chunks
	d := r.docs[documentID]
	d.Status = domain.DocStatusReady
	d.PageCount = pageCount
	d.ChunkCount = len(chunks)
	return nil
}

func (r *memoryIngestRepo) MarkDocumentFailed(_ context.Context, documentID, errMsg string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.docs[documentID]
	d.Status = domain.DocStatusFailed
	d.Error = &errMsg
	return nil
}

func (r *memoryIngestRepo) RecoverStuckDocuments(_ context.Context, staleAfter time.Duration) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var count int64
	cutoff := time.Now().Add(-staleAfter)
	for _, id := range r.order {
		d := r.docs[id]
		if d.Status == domain.DocStatusProcessing && d.ClaimedAt != nil && d.ClaimedAt.Before(cutoff) {
			d.Status = domain.DocStatusUploaded
			d.ClaimedAt = nil
			count++
		}
	}
	return count, nil
}

func (r *memoryIngestRepo) snapshot(id string) domain.Document {
	r.mu.Lock()
	defer r.mu.Unlock()
	return *r.docs[id]
}

func TestIngestionWorkerPool_RealPDFAndInvalidPDF(t *testing.T) {
	store, err := infrastructure.NewLocalObjectStore(t.TempDir())
	require.NoError(t, err)

	pdfPath := filepath.Join("..", "..", "testdata", "docs", "The risk of AI.pdf")
	pdfBytes, err := os.ReadFile(pdfPath)
	if os.IsNotExist(err) {
		t.Skip("The risk of AI.pdf not present")
	}
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, store.Put(ctx, "ws_1/real.pdf", pdfBytes))
	require.NoError(t, store.Put(ctx, "ws_1/corrupt.pdf", []byte("not-a-valid-pdf")))

	repo := newMemoryIngestRepo(
		domain.Document{
			ID: "doc_real", WorkspaceID: "ws_1", StoredPath: "ws_1/real.pdf",
			ContentType: domain.ContentTypePDF, Status: domain.DocStatusUploaded,
		},
		domain.Document{
			ID: "doc_corrupt", WorkspaceID: "ws_1", StoredPath: "ws_1/corrupt.pdf",
			ContentType: domain.ContentTypePDF, Status: domain.DocStatusUploaded,
		},
	)

	pool := NewIngestionWorkerPool(
		repo,
		repo,
		store,
		infrastructure.NewDocumentExtractor(),
		infrastructure.NewRuneChunker(500, 800, 80),
		infrastructure.NewFakeEmbedder(768),
		IngestionWorkerConfig{
			WorkerCount:      2,
			PollInterval:     10 * time.Millisecond,
			RecoveryInterval: 50 * time.Millisecond,
		},
	)

	pool.Start(ctx)
	require.Eventually(t, func() bool {
		d1 := repo.snapshot("doc_real")
		d2 := repo.snapshot("doc_corrupt")
		return d1.Status == domain.DocStatusReady && d2.Status == domain.DocStatusFailed
	}, 5*time.Second, 20*time.Millisecond)

	shutCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	require.NoError(t, pool.StopAndWait(shutCtx))

	realDoc := repo.snapshot("doc_real")
	require.Equal(t, 4, realDoc.PageCount)
	require.Greater(t, realDoc.ChunkCount, 0)

	corruptDoc := repo.snapshot("doc_corrupt")
	require.NotNil(t, corruptDoc.Error)
}

func TestIngestionWorkerPool_RecoversStuckDocument(t *testing.T) {
	store, err := infrastructure.NewLocalObjectStore(t.TempDir())
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, store.Put(ctx, "ws_1/stuck.txt", []byte("Recovered document content.")))

	stale := time.Now().Add(-15 * time.Minute)
	repo := newMemoryIngestRepo(
		domain.Document{
			ID:          "doc_stuck",
			WorkspaceID: "ws_1",
			StoredPath:  "ws_1/stuck.txt",
			ContentType: domain.ContentTypeTXT,
			Status:      domain.DocStatusProcessing,
			ClaimedAt:   &stale,
		},
	)

	pool := NewIngestionWorkerPool(
		repo,
		repo,
		store,
		infrastructure.NewDocumentExtractor(),
		infrastructure.NewRuneChunker(500, 800, 80),
		infrastructure.NewFakeEmbedder(768),
		IngestionWorkerConfig{
			WorkerCount:      1,
			PollInterval:     10 * time.Millisecond,
			RecoveryInterval: 20 * time.Millisecond,
			StuckAfter:       10 * time.Minute,
		},
	)

	pool.Start(ctx)
	require.Eventually(t, func() bool {
		return repo.snapshot("doc_stuck").Status == domain.DocStatusReady
	}, 2*time.Second, 10*time.Millisecond)

	shutCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	require.NoError(t, pool.StopAndWait(shutCtx))
}
