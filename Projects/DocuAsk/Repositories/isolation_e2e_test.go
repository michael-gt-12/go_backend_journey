package repositories_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"docuask/Delivery/controllers"
	"docuask/Delivery/routers"
	"docuask/Delivery/workers"
	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
	repositories "docuask/Repositories"
	usecases "docuask/Usecases"
)

func TestWorkspaceIsolation_AllDataEndpoints(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping workspace-isolation integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	require.NoError(t, pool.Ping(ctx))

	cleanup := func() {
		_, _ = pool.Exec(context.Background(), "TRUNCATE TABLE messages, conversations, chunks, documents, refresh_tokens, users, workspaces RESTART IDENTITY CASCADE")
	}
	cleanup()
	t.Cleanup(func() {
		cleanup()
		pool.Close()
	})

	store, err := infrastructure.NewLocalObjectStore(t.TempDir())
	require.NoError(t, err)
	embedder := infrastructure.NewFakeEmbedder(768)
	llm := infrastructure.NewFakeClient()
	tokenSvc, err := infrastructure.NewJWTService("isolation-test-jwt-secret", 15*time.Minute)
	require.NoError(t, err)

	authRepo := repositories.NewPostgresAuthRepository(pool)
	docRepo := repositories.NewPostgresDocumentRepository(pool)
	vectorStore := repositories.NewVectorStore(pool)
	convRepo := repositories.NewPostgresConversationRepository(pool)

	authUC := usecases.NewAuthUsecase(authRepo, infrastructure.NewBcryptHasher(), tokenSvc, 24*time.Hour, 5*time.Second)
	docUC := usecases.NewDocumentUsecase(docRepo, store, 10*1024*1024, 5*time.Second, 10*time.Second)
	searchUC := usecases.NewSearchUsecase(vectorStore, embedder, 5*time.Second, 5*time.Second)
	askUC := usecases.NewAskUsecase(vectorStore, convRepo, embedder, llm, usecases.AskConfig{
		TopK:     5,
		MinScore: 0.1,
	})
	convUC := usecases.NewConversationUsecase(convRepo, 5*time.Second)

	gin.SetMode(gin.TestMode)
	r := routers.SetupRouter(
		pool,
		controllers.NewAuthController(authUC),
		controllers.NewDocumentController(docUC, 10*1024*1024),
		controllers.NewSearchController(searchUC),
		controllers.NewAskController(askUC),
		controllers.NewConversationController(convUC),
		tokenSvc,
	)

	workerPool := workers.NewIngestionWorkerPool(
		docRepo,
		docRepo,
		store,
		infrastructure.NewDocumentExtractor(),
		infrastructure.NewRuneChunker(500, 800, 80),
		embedder,
		workers.IngestionWorkerConfig{
			WorkerCount:      1,
			PollInterval:     20 * time.Millisecond,
			RecoveryInterval: time.Minute,
		},
	)
	workerPool.Start(ctx)
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutCancel()
		_ = workerPool.StopAndWait(shutCtx)
	}()

	// Register and log in User A and User B (separate workspaces).
	tokA := registerAndLoginTestUser(t, r, "iso_user_a", "password123")
	tokB := registerAndLoginTestUser(t, r, "iso_user_b", "password123")

	// User A uploads a document.
	docID := uploadTestDocument(t, r, tokA, "handbook.txt", []byte("The probation period for new hires is 90 days."))
	require.Eventually(t, func() bool {
		req := httptest.NewRequest(http.MethodGet, "/documents/"+docID, nil)
		req.Header.Set("Authorization", "Bearer "+tokA)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			return false
		}
		var d domain.Document
		_ = json.Unmarshal(w.Body.Bytes(), &d)
		return d.Status == domain.DocStatusReady
	}, 5*time.Second, 25*time.Millisecond)

	// User A asks a question -> creates conversation and citations.
	reqAskA := httptest.NewRequest(http.MethodPost, "/ask", bytes.NewBufferString(`{"question":"How long is the probation period?"}`))
	reqAskA.Header.Set("Authorization", "Bearer "+tokA)
	wAskA := httptest.NewRecorder()
	r.ServeHTTP(wAskA, reqAskA)
	require.Equal(t, http.StatusOK, wAskA.Code)
	var askRespA domain.AskResponse
	require.NoError(t, json.Unmarshal(wAskA.Body.Bytes(), &askRespA))
	require.NotEmpty(t, askRespA.ConversationID)
	require.NotEmpty(t, askRespA.Citations)
	convID := askRespA.ConversationID

	// --- Verify User B cannot access ANY of User A's data (NFR-4) ---

	// 1. GET /documents -> empty for User B.
	wListDocs := doAuthReq(r, http.MethodGet, "/documents", tokB, nil)
	require.Equal(t, http.StatusOK, wListDocs.Code)
	require.Equal(t, "0", wListDocs.Header().Get("X-Total-Count"))

	// 2. GET /documents/:id -> 404 for User B.
	wGetDoc := doAuthReq(r, http.MethodGet, "/documents/"+docID, tokB, nil)
	require.Equal(t, http.StatusNotFound, wGetDoc.Code)

	// 3. DELETE /documents/:id -> 404 for User B.
	wDelDoc := doAuthReq(r, http.MethodDelete, "/documents/"+docID, tokB, nil)
	require.Equal(t, http.StatusNotFound, wDelDoc.Code)

	// 4. GET /search -> empty for User B.
	wSearch := doAuthReq(r, http.MethodGet, "/search?q=probation+period", tokB, nil)
	require.Equal(t, http.StatusOK, wSearch.Code)
	var searchRes []domain.SearchResult
	require.NoError(t, json.Unmarshal(wSearch.Body.Bytes(), &searchRes))
	require.Empty(t, searchRes)

	// 5. POST /ask -> cannot retrieve User A's chunks (must refuse).
	wAskB := doAuthReq(r, http.MethodPost, "/ask", tokB, []byte(`{"question":"How long is the probation period?"}`))
	require.Equal(t, http.StatusOK, wAskB.Code)
	var askRespB domain.AskResponse
	require.NoError(t, json.Unmarshal(wAskB.Body.Bytes(), &askRespB))
	require.Equal(t, domain.RefusalAnswer, askRespB.Answer)
	require.Empty(t, askRespB.Citations)

	// 6. POST /ask with User A's conversation_id -> 404.
	wAskConvB := doAuthReq(r, http.MethodPost, "/ask", tokB, []byte(`{"question":"Follow up","conversation_id":"`+convID+`"}`))
	require.Equal(t, http.StatusNotFound, wAskConvB.Code)

	// 7. POST /ask/stream with User A's conversation_id -> 404.
	wStreamConvB := doAuthReq(r, http.MethodPost, "/ask/stream", tokB, []byte(`{"question":"Follow up","conversation_id":"`+convID+`"}`))
	require.Equal(t, http.StatusNotFound, wStreamConvB.Code)

	// 8. GET /conversations -> User B has only their own refusal conversation from step 5, never User A's convID.
	wListConvs := doAuthReq(r, http.MethodGet, "/conversations", tokB, nil)
	require.Equal(t, http.StatusOK, wListConvs.Code)
	require.Equal(t, "1", wListConvs.Header().Get("X-Total-Count"))
	var convsB []domain.Conversation
	require.NoError(t, json.Unmarshal(wListConvs.Body.Bytes(), &convsB))
	require.Len(t, convsB, 1)
	require.NotEqual(t, convID, convsB[0].ID)

	// 9. GET /conversations/:id -> 404 for User B.
	wGetConv := doAuthReq(r, http.MethodGet, "/conversations/"+convID, tokB, nil)
	require.Equal(t, http.StatusNotFound, wGetConv.Code)

	// Confirm User A's document and conversation are still intact.
	require.Equal(t, http.StatusOK, doAuthReq(r, http.MethodGet, "/documents/"+docID, tokA, nil).Code)
	require.Equal(t, http.StatusOK, doAuthReq(r, http.MethodGet, "/conversations/"+convID, tokA, nil).Code)
}

func registerAndLoginTestUser(t *testing.T, r *gin.Engine, username, password string) string {
	t.Helper()
	creds := `{"username":"` + username + `","password":"` + password + `"}`
	wReg := httptest.NewRecorder()
	r.ServeHTTP(wReg, httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(creds)))
	require.Equal(t, http.StatusCreated, wReg.Code)

	wLogin := httptest.NewRecorder()
	r.ServeHTTP(wLogin, httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(creds)))
	require.Equal(t, http.StatusOK, wLogin.Code)
	var tok domain.AuthTokens
	require.NoError(t, json.Unmarshal(wLogin.Body.Bytes(), &tok))
	return tok.AccessToken
}

func uploadTestDocument(t *testing.T, r *gin.Engine, token, filename string, content []byte) string {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = fw.Write(content)
	require.NoError(t, err)
	require.NoError(t, mw.Close())

	req := httptest.NewRequest(http.MethodPost, "/documents", &buf)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusAccepted, w.Code)

	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return resp["document_id"]
}

func doAuthReq(r *gin.Engine, method, path, token string, body []byte) *httptest.ResponseRecorder {
	var reader *bytes.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
