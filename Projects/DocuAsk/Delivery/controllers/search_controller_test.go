package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"docuask/Delivery/middleware"
	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
	usecases "docuask/Usecases"
)

type stubSearchRepoCtrl struct{}

func (r *stubSearchRepoCtrl) SearchChunks(_ context.Context, workspaceID, _ string, _ []float32, k int, _ float64) ([]domain.SearchResult, error) {
	return []domain.SearchResult{
		{
			ChunkID:      "chk_1",
			DocumentID:   "doc_1",
			DocumentName: "The risk of AI.pdf",
			Page:         1,
			Position:     0,
			Score:        0.91,
			Text:         "AI risks in workspace " + workspaceID,
		},
	}, nil
}

func TestSearchController_Endpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens, err := infrastructure.NewJWTService("test-jwt-secret", 15*time.Minute)
	require.NoError(t, err)
	tok, _, err := tokens.GenerateAccessToken(domain.User{ID: "u1", WorkspaceID: "ws_1", Username: "a", Role: domain.RoleOwner})
	require.NoError(t, err)

	uc := usecases.NewSearchUsecase(&stubSearchRepoCtrl{}, infrastructure.NewFakeEmbedder(768), 2*time.Second, 2*time.Second)
	ctrl := NewSearchController(uc)

	r := gin.New()
	r.GET("/search", middleware.JWTAuth(tokens), ctrl.Search)

	// Unauthenticated -> 401.
	w401 := httptest.NewRecorder()
	r.ServeHTTP(w401, httptest.NewRequest(http.MethodGet, "/search?q=ai", nil))
	require.Equal(t, http.StatusUnauthorized, w401.Code)

	// Empty q -> 400.
	w400 := httptest.NewRecorder()
	req400 := httptest.NewRequest(http.MethodGet, "/search?q=", nil)
	req400.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(w400, req400)
	require.Equal(t, http.StatusBadRequest, w400.Code)

	// Invalid k -> 400.
	wBadK := httptest.NewRecorder()
	reqBadK := httptest.NewRequest(http.MethodGet, "/search?q=ai&k=20", nil)
	reqBadK.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(wBadK, reqBadK)
	require.Equal(t, http.StatusBadRequest, wBadK.Code)

	// Valid search -> 200.
	wOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodGet, "/search?q=risk+of+AI&k=3&min_score=0.2", nil)
	reqOK.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(wOK, reqOK)
	require.Equal(t, http.StatusOK, wOK.Code)

	var results []domain.SearchResult
	require.NoError(t, json.Unmarshal(wOK.Body.Bytes(), &results))
	require.Len(t, results, 1)
	require.Equal(t, "The risk of AI.pdf", results[0].DocumentName)
	require.Equal(t, 1, results[0].Page)
}
