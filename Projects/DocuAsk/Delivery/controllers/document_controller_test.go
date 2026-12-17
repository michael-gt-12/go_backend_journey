package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"docuask/Delivery/middleware"
	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
	usecases "docuask/Usecases"
)

type stubDocRepo struct {
	mu     sync.Mutex
	docs   map[string]domain.Document
	nextID int
}

func newStubDocRepo() *stubDocRepo {
	return &stubDocRepo{docs: make(map[string]domain.Document)}
}

func (r *stubDocRepo) FindActiveBySHA256(_ context.Context, workspaceID, sha256 string) (*domain.Document, error) {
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

func (r *stubDocRepo) CreateDocument(_ context.Context, doc domain.Document) (domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	doc.ID = "doc_" + strconv.Itoa(r.nextID)
	r.docs[doc.ID] = doc
	return doc, nil
}

func (r *stubDocRepo) ListDocuments(_ context.Context, workspaceID string, _ domain.DocumentFilter) ([]domain.Document, int64, error) {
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

func (r *stubDocRepo) GetDocument(_ context.Context, workspaceID, documentID string) (domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.docs[documentID]
	if !ok || d.WorkspaceID != workspaceID {
		return domain.Document{}, domain.ErrDocumentNotFound
	}
	return d, nil
}

func (r *stubDocRepo) DeleteDocument(_ context.Context, workspaceID, documentID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.docs[documentID]
	if !ok || d.WorkspaceID != workspaceID {
		return "", domain.ErrDocumentNotFound
	}
	delete(r.docs, documentID)
	return d.StoredPath, nil
}

func (r *stubDocRepo) ClaimNextDocument(_ context.Context) (*domain.Document, error) {
	return nil, nil
}
func (r *stubDocRepo) MarkDocumentReady(_ context.Context, _ string, _, _ int) error {
	return nil
}
func (r *stubDocRepo) MarkDocumentFailed(_ context.Context, _, _ string) error {
	return nil
}
func (r *stubDocRepo) RecoverStuckDocuments(_ context.Context, _ time.Duration) (int64, error) {
	return 0, nil
}

func multipartUploadReq(t *testing.T, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fw, err := w.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = fw.Write(content)
	require.NoError(t, err)
	require.NoError(t, w.Close())

	req := httptest.NewRequest(http.MethodPost, "/documents", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestDocumentController_Endpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens, err := infrastructure.NewJWTService("test-jwt-secret", 15*time.Minute)
	require.NoError(t, err)
	tokA, _, err := tokens.GenerateAccessToken(domain.User{ID: "u1", WorkspaceID: "ws_1", Username: "a", Role: domain.RoleOwner})
	require.NoError(t, err)
	tokB, _, err := tokens.GenerateAccessToken(domain.User{ID: "u2", WorkspaceID: "ws_2", Username: "b", Role: domain.RoleOwner})
	require.NoError(t, err)

	store, err := infrastructure.NewLocalObjectStore(t.TempDir())
	require.NoError(t, err)
	repo := newStubDocRepo()
	const maxBytes = 1024
	uc := usecases.NewDocumentUsecase(repo, store, maxBytes, 2*time.Second, 5*time.Second)
	ctrl := NewDocumentController(uc, maxBytes)

	r := gin.New()
	grp := r.Group("/documents")
	grp.Use(middleware.JWTAuth(tokens))
	grp.POST("", ctrl.Upload)
	grp.GET("", ctrl.List)
	grp.GET("/:id", ctrl.Get)
	grp.DELETE("/:id", ctrl.Delete)

	// 1. Unauthenticated -> 401.
	w401 := httptest.NewRecorder()
	r.ServeHTTP(w401, httptest.NewRequest(http.MethodGet, "/documents", nil))
	require.Equal(t, http.StatusUnauthorized, w401.Code)

	// 2. Empty file -> 400.
	reqEmpty := multipartUploadReq(t, "empty.txt", nil)
	reqEmpty.Header.Set("Authorization", "Bearer "+tokA)
	w400 := httptest.NewRecorder()
	r.ServeHTTP(w400, reqEmpty)
	require.Equal(t, http.StatusBadRequest, w400.Code)

	// 3. Oversized file -> 413.
	reqBig := multipartUploadReq(t, "big.txt", bytes.Repeat([]byte("a"), maxBytes+10))
	reqBig.Header.Set("Authorization", "Bearer "+tokA)
	w413 := httptest.NewRecorder()
	r.ServeHTTP(w413, reqBig)
	require.Equal(t, http.StatusRequestEntityTooLarge, w413.Code)

	// 4. Extension mismatch -> 415.
	reqBadType := multipartUploadReq(t, "evil.pdf", []byte("not a pdf"))
	reqBadType.Header.Set("Authorization", "Bearer "+tokA)
	w415 := httptest.NewRecorder()
	r.ServeHTTP(w415, reqBadType)
	require.Equal(t, http.StatusUnsupportedMediaType, w415.Code)

	// 5. Valid TXT upload -> 202.
	reqOK := multipartUploadReq(t, "notes.txt", []byte("DocuAsk handbook content"))
	reqOK.Header.Set("Authorization", "Bearer "+tokA)
	w202 := httptest.NewRecorder()
	r.ServeHTTP(w202, reqOK)
	require.Equal(t, http.StatusAccepted, w202.Code)
	var upResp map[string]any
	require.NoError(t, json.Unmarshal(w202.Body.Bytes(), &upResp))
	docID := upResp["document_id"].(string)

	// 6. Duplicate upload -> 200.
	reqDup := multipartUploadReq(t, "notes.txt", []byte("DocuAsk handbook content"))
	reqDup.Header.Set("Authorization", "Bearer "+tokA)
	w200 := httptest.NewRecorder()
	r.ServeHTTP(w200, reqDup)
	require.Equal(t, http.StatusOK, w200.Code)

	// 7. Workspace isolation: user B gets 404 on user A's doc.
	reqOther := httptest.NewRequest(http.MethodGet, "/documents/"+docID, nil)
	reqOther.Header.Set("Authorization", "Bearer "+tokB)
	w404 := httptest.NewRecorder()
	r.ServeHTTP(w404, reqOther)
	require.Equal(t, http.StatusNotFound, w404.Code)

	// 8. List documents -> 200 + headers.
	reqList := httptest.NewRequest(http.MethodGet, "/documents?page=1&limit=10", nil)
	reqList.Header.Set("Authorization", "Bearer "+tokA)
	wList := httptest.NewRecorder()
	r.ServeHTTP(wList, reqList)
	require.Equal(t, http.StatusOK, wList.Code)
	require.Equal(t, "1", wList.Header().Get("X-Total-Count"))

	// 9. Delete -> 204.
	reqDel := httptest.NewRequest(http.MethodDelete, "/documents/"+docID, nil)
	reqDel.Header.Set("Authorization", "Bearer "+tokA)
	w204 := httptest.NewRecorder()
	r.ServeHTTP(w204, reqDel)
	require.Equal(t, http.StatusNoContent, w204.Code)
}
