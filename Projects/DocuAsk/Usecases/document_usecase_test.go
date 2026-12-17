package usecases

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "docuask/Domain"
)

type memoryObjectStore struct {
	mu   sync.Mutex
	data map[string][]byte
}

func newMemoryObjectStore() *memoryObjectStore {
	return &memoryObjectStore{data: make(map[string][]byte)}
}

func (s *memoryObjectStore) Put(_ context.Context, key string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = append([]byte(nil), data...)
	return nil
}

func (s *memoryObjectStore) Get(_ context.Context, key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data[key], nil
}

func (s *memoryObjectStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
	return nil
}

type memoryDocumentRepo struct {
	mu     sync.Mutex
	docs   map[string]domain.Document
	nextID int
}

func newMemoryDocumentRepo() *memoryDocumentRepo {
	return &memoryDocumentRepo{docs: make(map[string]domain.Document)}
}

func (r *memoryDocumentRepo) FindActiveBySHA256(_ context.Context, workspaceID, sha256 string) (*domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.docs {
		if d.WorkspaceID == workspaceID && d.SHA256 == sha256 && d.Status != domain.DocStatusFailed {
			cp := d
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memoryDocumentRepo) CreateDocument(_ context.Context, doc domain.Document) (domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	doc.ID = "doc_" + strconv.Itoa(r.nextID)
	r.docs[doc.ID] = doc
	return doc, nil
}

func (r *memoryDocumentRepo) ListDocuments(_ context.Context, workspaceID string, _ domain.DocumentFilter) ([]domain.Document, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Document
	for _, d := range r.docs {
		if d.WorkspaceID == workspaceID {
			out = append(out, d)
		}
	}
	return out, int64(len(out)), nil
}

func (r *memoryDocumentRepo) GetDocument(_ context.Context, workspaceID, documentID string) (domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.docs[documentID]
	if !ok || d.WorkspaceID != workspaceID {
		return domain.Document{}, domain.ErrDocumentNotFound
	}
	return d, nil
}

func (r *memoryDocumentRepo) DeleteDocument(_ context.Context, workspaceID, documentID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.docs[documentID]
	if !ok || d.WorkspaceID != workspaceID {
		return "", domain.ErrDocumentNotFound
	}
	delete(r.docs, documentID)
	return d.StoredPath, nil
}

func (r *memoryDocumentRepo) ClaimNextDocument(_ context.Context) (*domain.Document, error) {
	return nil, nil
}
func (r *memoryDocumentRepo) MarkDocumentReady(_ context.Context, _ string, _, _ int) error {
	return nil
}
func (r *memoryDocumentRepo) MarkDocumentFailed(_ context.Context, _, _ string) error {
	return nil
}
func (r *memoryDocumentRepo) RecoverStuckDocuments(_ context.Context, _ time.Duration) (int64, error) {
	return 0, nil
}

func TestDocumentUsecase_UploadDedupTypeCheckAndIsolation(t *testing.T) {
	repo := newMemoryDocumentRepo()
	store := newMemoryObjectStore()
	uc := NewDocumentUsecase(repo, store, 10*1024*1024, 2*time.Second, 5*time.Second)
	ctx := context.Background()

	// Extension mismatch (.pdf with plain text) -> ErrUnsupportedMediaType (FR-8).
	_, err := uc.Upload(ctx, "ws_1", "usr_1", "fake.pdf", []byte("just plain text"))
	require.ErrorIs(t, err, domain.ErrUnsupportedMediaType)

	// Valid PDF upload -> created.
	pdfBytes := []byte("%PDF-1.4\nhello")
	res1, err := uc.Upload(ctx, "ws_1", "usr_1", "guide.pdf", pdfBytes)
	require.NoError(t, err)
	require.False(t, res1.Duplicate)
	require.Equal(t, domain.DocStatusUploaded, res1.Document.Status)
	require.Len(t, store.data, 1)

	// Same SHA-256 in same workspace -> Duplicate=true, no second file stored (FR-12).
	res2, err := uc.Upload(ctx, "ws_1", "usr_1", "guide-copy.pdf", pdfBytes)
	require.NoError(t, err)
	require.True(t, res2.Duplicate)
	require.Equal(t, res1.Document.ID, res2.Document.ID)
	require.Len(t, store.data, 1)

	// Workspace isolation: ws_2 cannot read or delete ws_1's document (NFR-4).
	_, err = uc.Get(ctx, "ws_2", res1.Document.ID)
	require.ErrorIs(t, err, domain.ErrDocumentNotFound)
	err = uc.Delete(ctx, "ws_2", res1.Document.ID)
	require.ErrorIs(t, err, domain.ErrDocumentNotFound)

	// Owner workspace can delete both DB record and stored object (FR-15).
	require.NoError(t, uc.Delete(ctx, "ws_1", res1.Document.ID))
	require.Empty(t, store.data)
}
