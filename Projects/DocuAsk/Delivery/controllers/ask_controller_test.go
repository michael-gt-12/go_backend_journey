package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"docuask/Delivery/middleware"
	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
	usecases "docuask/Usecases"
)

type stubAskSearchRepo struct {
	results []domain.SearchResult
}

func (r *stubAskSearchRepo) SearchChunks(_ context.Context, _, _ string, _ []float32, _ int, _ float64) ([]domain.SearchResult, error) {
	return r.results, nil
}

type stubAskConvRepo struct{}

func (r *stubAskConvRepo) EnsureConversation(_ context.Context, _, conversationID, _ string) (string, error) {
	if conversationID == "other-conv" {
		return "", domain.ErrConversationNotFound
	}
	return "conv_1", nil
}

func (r *stubAskConvRepo) SaveAskExchange(_ context.Context, _ domain.SaveAskExchangeParams) (string, error) {
	return "msg_1", nil
}
func (r *stubAskConvRepo) ListConversations(_ context.Context, _ string, _ domain.ConversationFilter) ([]domain.Conversation, int64, error) {
	return nil, 0, nil
}
func (r *stubAskConvRepo) GetConversation(_ context.Context, _, _ string) (domain.ConversationDetail, error) {
	return domain.ConversationDetail{}, nil
}
func (r *stubAskConvRepo) GetRecentMessages(_ context.Context, _, _ string, _ int) ([]domain.Message, error) {
	return nil, nil
}

func TestAskController_Endpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens, err := infrastructure.NewJWTService("test-jwt-secret", 15*time.Minute)
	require.NoError(t, err)
	tok, _, err := tokens.GenerateAccessToken(domain.User{ID: "u1", WorkspaceID: "ws_1", Username: "a", Role: domain.RoleOwner})
	require.NoError(t, err)

	chunks := []domain.SearchResult{
		{ChunkID: "c1", DocumentID: "d1", DocumentName: "The risk of AI.pdf", Page: 1, Score: 0.85, Text: "AI risks"},
	}

	buildRouter := func(llm domain.LLMClient) *gin.Engine {
		uc := usecases.NewAskUsecase(&stubAskSearchRepo{results: chunks}, &stubAskConvRepo{}, infrastructure.NewFakeEmbedder(768), llm, usecases.AskConfig{})
		ctrl := NewAskController(uc)
		r := gin.New()
		r.POST("/ask", middleware.JWTAuth(tokens), ctrl.Ask)
		r.POST("/ask/stream", middleware.JWTAuth(tokens), ctrl.AskStream)
		return r
	}

	r := buildRouter(infrastructure.NewFakeClient())

	// 1. Unauthenticated -> 401.
	w401 := httptest.NewRecorder()
	r.ServeHTTP(w401, httptest.NewRequest(http.MethodPost, "/ask", bytes.NewBufferString(`{"question":"hi"}`)))
	require.Equal(t, http.StatusUnauthorized, w401.Code)

	// 2. Empty question -> 400.
	w400 := httptest.NewRecorder()
	req400 := httptest.NewRequest(http.MethodPost, "/ask", bytes.NewBufferString(`{"question":""}`))
	req400.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(w400, req400)
	require.Equal(t, http.StatusBadRequest, w400.Code)

	// 3. Unknown conversation -> 404.
	w404 := httptest.NewRecorder()
	req404 := httptest.NewRequest(http.MethodPost, "/ask", bytes.NewBufferString(`{"question":"hi","conversation_id":"other-conv"}`))
	req404.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(w404, req404)
	require.Equal(t, http.StatusNotFound, w404.Code)

	// 4. Valid -> 200 with citations.
	w200 := httptest.NewRecorder()
	req200 := httptest.NewRequest(http.MethodPost, "/ask", bytes.NewBufferString(`{"question":"What are AI risks?"}`))
	req200.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(w200, req200)
	require.Equal(t, http.StatusOK, w200.Code)
	var askResp domain.AskResponse
	require.NoError(t, json.Unmarshal(w200.Body.Bytes(), &askResp))
	require.Len(t, askResp.Citations, 1)

	// 5. Malformed LLM -> 502.
	rBad := buildRouter(&infrastructure.FakeClient{CannedContent: "{bad", Model: "fake"})
	w502 := httptest.NewRecorder()
	req502 := httptest.NewRequest(http.MethodPost, "/ask", bytes.NewBufferString(`{"question":"What are AI risks?"}`))
	req502.Header.Set("Authorization", "Bearer "+tok)
	rBad.ServeHTTP(w502, req502)
	require.Equal(t, http.StatusBadGateway, w502.Code)

	// 6. Rate limited -> 503 with Retry-After.
	rRL := buildRouter(&infrastructure.FakeClient{Err: &domain.RateLimitError{RetryAfter: 12 * time.Second}})
	w503 := httptest.NewRecorder()
	req503 := httptest.NewRequest(http.MethodPost, "/ask", bytes.NewBufferString(`{"question":"What are AI risks?"}`))
	req503.Header.Set("Authorization", "Bearer "+tok)
	rRL.ServeHTTP(w503, req503)
	require.Equal(t, http.StatusServiceUnavailable, w503.Code)
	require.Equal(t, "12", w503.Header().Get("Retry-After"))

	// 7. Streaming SSE -> 200 text/event-stream with token, citations, done.
	wStream := httptest.NewRecorder()
	reqStream := httptest.NewRequest(http.MethodPost, "/ask/stream", bytes.NewBufferString(`{"question":"What are AI risks?"}`))
	reqStream.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(wStream, reqStream)
	require.Equal(t, http.StatusOK, wStream.Code)
	require.Contains(t, wStream.Header().Get("Content-Type"), "text/event-stream")
	body := wStream.Body.String()
	require.True(t, strings.Contains(body, "event: token"))
	require.True(t, strings.Contains(body, "event: citations"))
	require.True(t, strings.Contains(body, "event: done"))
}
