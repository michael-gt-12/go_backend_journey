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

type stubConvRepoCtrl struct{}

func (r *stubConvRepoCtrl) EnsureConversation(_ context.Context, _, _, _ string) (string, error) {
	return "c1", nil
}
func (r *stubConvRepoCtrl) SaveAskExchange(_ context.Context, _ domain.SaveAskExchangeParams) (string, error) {
	return "m1", nil
}
func (r *stubConvRepoCtrl) ListConversations(_ context.Context, userID string, _ domain.ConversationFilter) ([]domain.Conversation, int64, error) {
	if userID != "u1" {
		return []domain.Conversation{}, 0, nil
	}
	return []domain.Conversation{{ID: "c1", UserID: "u1", Title: "AI Risks"}}, 1, nil
}
func (r *stubConvRepoCtrl) GetConversation(_ context.Context, userID, conversationID string) (domain.ConversationDetail, error) {
	if userID != "u1" || conversationID != "c1" {
		return domain.ConversationDetail{}, domain.ErrConversationNotFound
	}
	return domain.ConversationDetail{
		Conversation: domain.Conversation{ID: "c1", UserID: "u1", Title: "AI Risks"},
		Messages:     []domain.Message{{ID: "m1", Role: "user", Content: "Hi"}},
	}, nil
}
func (r *stubConvRepoCtrl) GetRecentMessages(_ context.Context, _, _ string, _ int) ([]domain.Message, error) {
	return nil, nil
}

func TestConversationController_Endpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens, err := infrastructure.NewJWTService("test-jwt-secret", 15*time.Minute)
	require.NoError(t, err)
	tok1, _, err := tokens.GenerateAccessToken(domain.User{ID: "u1", WorkspaceID: "ws_1", Username: "a", Role: domain.RoleOwner})
	require.NoError(t, err)
	tok2, _, err := tokens.GenerateAccessToken(domain.User{ID: "u2", WorkspaceID: "ws_2", Username: "b", Role: domain.RoleOwner})
	require.NoError(t, err)

	ctrl := NewConversationController(usecases.NewConversationUsecase(&stubConvRepoCtrl{}, 2*time.Second))
	r := gin.New()
	grp := r.Group("/conversations")
	grp.Use(middleware.JWTAuth(tokens))
	grp.GET("", ctrl.List)
	grp.GET("/:id", ctrl.Get)

	// List u1 -> 1 item + headers.
	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, "/conversations", nil)
	req1.Header.Set("Authorization", "Bearer "+tok1)
	r.ServeHTTP(w1, req1)
	require.Equal(t, http.StatusOK, w1.Code)
	require.Equal(t, "1", w1.Header().Get("X-Total-Count"))

	// Get u1 -> 200 with messages.
	wGet := httptest.NewRecorder()
	reqGet := httptest.NewRequest(http.MethodGet, "/conversations/c1", nil)
	reqGet.Header.Set("Authorization", "Bearer "+tok1)
	r.ServeHTTP(wGet, reqGet)
	require.Equal(t, http.StatusOK, wGet.Code)
	var detail domain.ConversationDetail
	require.NoError(t, json.Unmarshal(wGet.Body.Bytes(), &detail))
	require.Len(t, detail.Messages, 1)

	// u2 cannot read u1's conversation -> 404.
	w404 := httptest.NewRecorder()
	req404 := httptest.NewRequest(http.MethodGet, "/conversations/c1", nil)
	req404.Header.Set("Authorization", "Bearer "+tok2)
	r.ServeHTTP(w404, req404)
	require.Equal(t, http.StatusNotFound, w404.Code)
}
