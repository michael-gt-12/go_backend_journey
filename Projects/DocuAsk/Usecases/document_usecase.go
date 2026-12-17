package usecases

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	domain "docuask/Domain"
)

// DocumentUsecase handles document upload, listing, reading, and deletion.
type DocumentUsecase interface {
	Upload(ctx context.Context, workspaceID, userID, filename string, data []byte) (domain.DocumentUploadResult, error)
	List(ctx context.Context, workspaceID string, filter domain.DocumentFilter) ([]domain.Document, int64, error)
	Get(ctx context.Context, workspaceID, documentID string) (domain.Document, error)
	Delete(ctx context.Context, workspaceID, documentID string) error
}

type documentUsecase struct {
	repo           domain.DocumentRepository
	store          domain.ObjectStore
	maxUploadBytes int64
	dbTimeout      time.Duration
	storageTimeout time.Duration
}

// NewDocumentUsecase creates a DocumentUsecase.
func NewDocumentUsecase(
	repo domain.DocumentRepository,
	store domain.ObjectStore,
	maxUploadBytes int64,
	dbTimeout time.Duration,
	storageTimeout time.Duration,
) DocumentUsecase {
	if maxUploadBytes <= 0 {
		maxUploadBytes = 10 * 1024 * 1024
	}
	if dbTimeout <= 0 {
		dbTimeout = 5 * time.Second
	}
	if storageTimeout <= 0 {
		storageTimeout = 30 * time.Second
	}
	return &documentUsecase{
		repo:           repo,
		store:          store,
		maxUploadBytes: maxUploadBytes,
		dbTimeout:      dbTimeout,
		storageTimeout: storageTimeout,
	}
}

func (u *documentUsecase) Upload(ctx context.Context, workspaceID, userID, filename string, data []byte) (domain.DocumentUploadResult, error) {
	if len(data) == 0 {
		return domain.DocumentUploadResult{}, fmt.Errorf("%w: uploaded file is empty", domain.ErrInvalidDocumentInput)
	}
	if int64(len(data)) > u.maxUploadBytes {
		return domain.DocumentUploadResult{}, fmt.Errorf("%w: file exceeds max upload size", domain.ErrInvalidDocumentInput)
	}

	contentType, err := detectAndValidateContentType(filename, data)
	if err != nil {
		return domain.DocumentUploadResult{}, err
	}

	sum := sha256.Sum256(data)
	hashHex := hex.EncodeToString(sum[:])

	dbCtx, cancelDB := context.WithTimeout(ctx, u.dbTimeout)
	defer cancelDB()

	existing, err := u.repo.FindActiveBySHA256(dbCtx, workspaceID, hashHex)
	if err != nil {
		return domain.DocumentUploadResult{}, err
	}
	if existing != nil {
		return domain.DocumentUploadResult{
			Document:  *existing,
			Duplicate: true,
		}, nil
	}

	objectKey := fmt.Sprintf("docuask/%s/%s.%s", workspaceID, randomHex16(), contentType)
	storeCtx, cancelStore := context.WithTimeout(ctx, u.storageTimeout)
	defer cancelStore()

	if err := u.store.Put(storeCtx, objectKey, data); err != nil {
		return domain.DocumentUploadResult{}, fmt.Errorf("store uploaded file: %w", err)
	}

	doc, err := u.repo.CreateDocument(dbCtx, domain.Document{
		WorkspaceID: workspaceID,
		UploadedBy:  userID,
		Filename:    filepath.Base(strings.TrimSpace(filename)),
		StoredPath:  objectKey,
		ContentType: contentType,
		SizeBytes:   int64(len(data)),
		SHA256:      hashHex,
		Status:      domain.DocStatusUploaded,
	})
	if err != nil {
		_ = u.store.Delete(context.Background(), objectKey)
		return domain.DocumentUploadResult{}, err
	}

	return domain.DocumentUploadResult{
		Document:  doc,
		Duplicate: false,
	}, nil
}

func (u *documentUsecase) List(ctx context.Context, workspaceID string, filter domain.DocumentFilter) ([]domain.Document, int64, error) {
	if filter.Page == 0 {
		filter.Page = 1
	}
	if filter.Limit == 0 {
		filter.Limit = 10
	}
	if filter.Page < 1 || filter.Limit < 1 || filter.Limit > 100 {
		return nil, 0, fmt.Errorf("%w: invalid pagination parameters", domain.ErrInvalidDocumentInput)
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	docs, total, err := u.repo.ListDocuments(dbCtx, workspaceID, filter)
	if err != nil {
		return nil, 0, err
	}
	if docs == nil {
		docs = []domain.Document{}
	}
	return docs, total, nil
}

func (u *documentUsecase) Get(ctx context.Context, workspaceID, documentID string) (domain.Document, error) {
	documentID = strings.TrimSpace(documentID)
	if documentID == "" {
		return domain.Document{}, domain.ErrDocumentNotFound
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	return u.repo.GetDocument(dbCtx, workspaceID, documentID)
}

func (u *documentUsecase) Delete(ctx context.Context, workspaceID, documentID string) error {
	documentID = strings.TrimSpace(documentID)
	if documentID == "" {
		return domain.ErrDocumentNotFound
	}

	dbCtx, cancelDB := context.WithTimeout(ctx, u.dbTimeout)
	defer cancelDB()

	storedPath, err := u.repo.DeleteDocument(dbCtx, workspaceID, documentID)
	if err != nil {
		return err
	}
	if storedPath != "" {
		storeCtx, cancelStore := context.WithTimeout(ctx, u.storageTimeout)
		defer cancelStore()
		_ = u.store.Delete(storeCtx, storedPath)
	}
	return nil
}

// detectAndValidateContentType enforces FR-8: extension AND magic bytes must match.
func detectAndValidateContentType(filename string, data []byte) (domain.ContentType, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	sniffed := http.DetectContentType(data)

	switch ext {
	case ".pdf":
		if !bytes.HasPrefix(data, []byte("%PDF-")) && sniffed != "application/pdf" {
			return "", fmt.Errorf("%w: file extension .pdf does not match content (%s)", domain.ErrUnsupportedMediaType, sniffed)
		}
		return domain.ContentTypePDF, nil

	case ".docx":
		if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
			return "", fmt.Errorf("%w: file extension .docx does not match zip/docx magic bytes", domain.ErrUnsupportedMediaType)
		}
		return domain.ContentTypeDOCX, nil

	case ".txt":
		if !utf8.Valid(data) || !strings.HasPrefix(sniffed, "text/plain") {
			return "", fmt.Errorf("%w: file extension .txt does not match plain UTF-8 text (%s)", domain.ErrUnsupportedMediaType, sniffed)
		}
		return domain.ContentTypeTXT, nil

	default:
		return "", fmt.Errorf("%w: only .txt, .pdf, and .docx are allowed", domain.ErrUnsupportedMediaType)
	}
}

func randomHex16() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
