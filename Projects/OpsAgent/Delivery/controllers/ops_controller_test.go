package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"opsagent/Delivery/middleware"
	domain "opsagent/Domain"
	infrastructure "opsagent/Infrastructure"
	tools "opsagent/Tools"
	usecases "opsagent/Usecases"
)

type memUserRepo struct {
	mu    sync.Mutex
	users map[string]domain.User
	seq   int
}

func newMemUserRepo() *memUserRepo {
	return &memUserRepo{users: make(map[string]domain.User)}
}

func (m *memUserRepo) CreateUser(_ context.Context, username, passwordHash string) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.users[username]; exists {
		return domain.User{}, domain.ErrConflict
	}
	m.seq++
	role := "staff"
	if m.seq == 1 {
		role = "manager"
	}
	u := domain.User{ID: fmt.Sprintf("user-%d", m.seq), Username: username, PasswordHash: passwordHash, Role: role}
	m.users[username] = u
	return u, nil
}

func (m *memUserRepo) GetByUsername(_ context.Context, username string) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[username]
	if !ok {
		return domain.User{}, domain.ErrUnauthorized
	}
	return u, nil
}

type memConvStore struct {
	mu    sync.Mutex
	convs map[string]domain.Conversation
	msgs  map[string][]domain.SavedMessage
	seq   int
}

func newMemConvStore() *memConvStore {
	return &memConvStore{
		convs: make(map[string]domain.Conversation),
		msgs:  make(map[string][]domain.SavedMessage),
	}
}

func (s *memConvStore) CreateConversation(_ context.Context, userID string) (domain.Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	id := fmt.Sprintf("conv-%d", s.seq)
	c := domain.Conversation{ID: id, UserID: userID}
	s.convs[id] = c
	return c, nil
}

func (s *memConvStore) GetConversationByIDForUser(_ context.Context, id, userID string) (domain.ConversationDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.convs[id]
	if !ok || c.UserID != userID {
		return domain.ConversationDetail{}, domain.ErrNotFound
	}
	return domain.ConversationDetail{Conversation: c, Messages: s.msgs[id]}, nil
}

func (s *memConvStore) AddMessage(_ context.Context, convID, role, content string) (domain.SavedMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := domain.SavedMessage{ConversationID: convID, Role: role, Content: content}
	s.msgs[convID] = append(s.msgs[convID], m)
	return m, nil
}

func (s *memConvStore) GetRecentMessages(_ context.Context, convID string, limit int) ([]domain.SavedMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	msgs := s.msgs[convID]
	if len(msgs) <= limit {
		return msgs, nil
	}
	return msgs[len(msgs)-limit:], nil
}

func (s *memConvStore) SaveToolCall(_ context.Context, _ domain.SavedToolCall) error {
	return nil
}

func TestAuthAndChatEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userRepo := newMemUserRepo()
	convRepo := newMemConvStore()
	hasher := infrastructure.NewBcryptHasher(4)
	jwtSvc := infrastructure.NewHS256JWTService("test-secret", time.Hour)
	authUC := usecases.NewAuthUsecase(userRepo, hasher, jwtSvc)

	reg := tools.NewRegistry()
	fakeLLM := infrastructure.NewFakeClient(domain.Response{Content: "Hello from OpsAgent!"})
	chatUC := usecases.NewAgentUsecase(fakeLLM, reg, convRepo, usecases.AgentConfig{MaxMessageChars: 20})

	authCtrl := NewAuthController(authUC)
	chatCtrl := NewChatController(chatUC)

	r := gin.New()
	r.Use(middleware.RequestIDMiddleware())
	r.POST("/register", authCtrl.Register)
	r.POST("/login", authCtrl.Login)
	authed := r.Group("/")
	authed.Use(middleware.JWTAuthMiddleware(jwtSvc))
	{
		authed.POST("/chat", chatCtrl.Chat)
		authed.GET("/conversations/:id", chatCtrl.GetConversation)
	}

	// First user is manager, second is staff (FR-1).
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"alice","password":"password123"}`)))
	require.Equal(t, http.StatusCreated, w1.Code)
	var u1 domain.User
	require.NoError(t, json.Unmarshal(w1.Body.Bytes(), &u1))
	require.Equal(t, "manager", u1.Role)

	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"bob","password":"password123"}`)))
	require.Equal(t, http.StatusCreated, w2.Code)
	var u2 domain.User
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &u2))
	require.Equal(t, "staff", u2.Role)

	// Login both.
	tok1 := loginHelper(t, r, "alice", "password123")
	tok2 := loginHelper(t, r, "bob", "password123")

	// Message > MaxMessageChars -> 413 (FR-7).
	wBig := httptest.NewRecorder()
	reqBig := httptest.NewRequest(http.MethodPost, "/chat", bytes.NewBufferString(`{"message":"`+strings.Repeat("a", 25)+`"}`))
	reqBig.Header.Set("Authorization", "Bearer "+tok1)
	r.ServeHTTP(wBig, reqBig)
	require.Equal(t, http.StatusRequestEntityTooLarge, wBig.Code)

	// Valid chat -> 200 with conversation_id and X-Request-ID.
	wChat := httptest.NewRecorder()
	reqChat := httptest.NewRequest(http.MethodPost, "/chat", bytes.NewBufferString(`{"message":"Hi"}`))
	reqChat.Header.Set("Authorization", "Bearer "+tok1)
	r.ServeHTTP(wChat, reqChat)
	require.Equal(t, http.StatusOK, wChat.Code)
	require.NotEmpty(t, wChat.Header().Get("X-Request-ID"))
	var chatResp domain.ChatResponse
	require.NoError(t, json.Unmarshal(wChat.Body.Bytes(), &chatResp))

	// Bob cannot read Alice's conversation -> 404 (FR-5).
	wOther := httptest.NewRecorder()
	reqOther := httptest.NewRequest(http.MethodGet, "/conversations/"+chatResp.ConversationID, nil)
	reqOther.Header.Set("Authorization", "Bearer "+tok2)
	r.ServeHTTP(wOther, reqOther)
	require.Equal(t, http.StatusNotFound, wOther.Code)
}

func loginHelper(t *testing.T, r *gin.Engine, username, password string) string {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{"username":"`+username+`","password":"`+password+`"}`)))
	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		AccessToken string `json:"access_token"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body.AccessToken
}
