package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"llmgateway/Delivery/middleware"
	domain "llmgateway/Domain"
	infrastructure "llmgateway/Infrastructure"
	usecases "llmgateway/Usecases"
)

type memTenantRepo struct {
	mu      sync.Mutex
	tenants map[string]domain.Tenant
	byName  map[string]string
	keys    map[string]domain.APIKey
	hashes  map[string]string
	seq     int
}

func newMemTenantRepo() *memTenantRepo {
	return &memTenantRepo{
		tenants: make(map[string]domain.Tenant),
		byName:  make(map[string]string),
		keys:    make(map[string]domain.APIKey),
		hashes:  make(map[string]string),
	}
}

func (m *memTenantRepo) CreateTenant(_ context.Context, name string, quota int64, ttl int) (domain.Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.byName[name]; exists {
		return domain.Tenant{}, domain.ErrTenantConflict
	}
	m.seq++
	id := fmt.Sprintf("tenant-%d", m.seq)
	t := domain.Tenant{ID: id, Name: name, MonthlyTokenQuota: quota, CacheTTLSeconds: ttl, CreatedAt: time.Now()}
	m.tenants[id] = t
	m.byName[name] = id
	return t, nil
}

func (m *memTenantRepo) GetTenantByID(_ context.Context, tenantID string) (domain.Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tenants[tenantID]
	if !ok {
		return domain.Tenant{}, domain.ErrNotFound
	}
	return t, nil
}

func (m *memTenantRepo) CreateAPIKey(_ context.Context, tenantID, keyHash, prefix string) (domain.APIKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tenants[tenantID]; !ok {
		return domain.APIKey{}, domain.ErrNotFound
	}
	m.seq++
	id := fmt.Sprintf("key-%d", m.seq)
	k := domain.APIKey{ID: id, TenantID: tenantID, Prefix: prefix, CreatedAt: time.Now()}
	m.keys[id] = k
	m.hashes[keyHash] = id
	return k, nil
}

func (m *memTenantRepo) RevokeAPIKey(_ context.Context, keyID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k, ok := m.keys[keyID]
	if !ok || k.RevokedAt != nil {
		return domain.ErrNotFound
	}
	now := time.Now()
	k.RevokedAt = &now
	m.keys[keyID] = k
	return nil
}

func (m *memTenantRepo) LookupActiveKeyByHash(_ context.Context, keyHash string) (domain.AuthContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.hashes[keyHash]
	if !ok {
		return domain.AuthContext{}, domain.ErrUnauthorized
	}
	k := m.keys[id]
	if k.RevokedAt != nil {
		return domain.AuthContext{}, domain.ErrUnauthorized
	}
	return domain.AuthContext{TenantID: k.TenantID, KeyID: k.ID}, nil
}

type memAliasRepo struct{}

func (memAliasRepo) GetTargetsByAlias(_ context.Context, alias string) ([]domain.AliasTarget, error) {
	if alias == "chat-fake" {
		return []domain.AliasTarget{{Alias: "chat-fake", Position: 1, Provider: "fake", Model: "fake"}}, nil
	}
	return nil, nil
}

func TestGateway_AdminAndChatFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newMemTenantRepo()
	adminUC := usecases.NewAdminUsecase(repo)
	chatUC := usecases.NewChatUsecase(memAliasRepo{}, repo, nil, nil, nil, nil, nil, map[string]domain.LLMClient{
		"fake": infrastructure.NewFakeClient(),
	}, usecases.ChatConfig{MaxOutputTokens: 1024})

	adminCtrl := NewAdminController(adminUC)
	chatCtrl := NewChatController(chatUC)

	r := gin.New()
	r.Use(middleware.RequestIDMiddleware())
	admin := r.Group("/admin")
	admin.Use(middleware.AdminAuthMiddleware("super-secret-admin"))
	{
		admin.POST("/tenants", adminCtrl.CreateTenant)
		admin.POST("/tenants/:id/keys", adminCtrl.CreateAPIKey)
		admin.DELETE("/keys/:id", adminCtrl.RevokeAPIKey)
	}
	v1 := r.Group("/v1")
	v1.Use(middleware.APIKeyAuthMiddleware(adminUC))
	{
		v1.POST("/chat", chatCtrl.Chat)
	}

	// Wrong admin token -> 401.
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/tenants", bytes.NewBufferString(`{"name":"team-a","monthly_token_quota":1000}`))
	req.Header.Set("Authorization", "Bearer wrong")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	// Create tenant -> 201, duplicate -> 409.
	wCreate := httptest.NewRecorder()
	reqCreate := httptest.NewRequest(http.MethodPost, "/admin/tenants", bytes.NewBufferString(`{"name":"team-a","monthly_token_quota":1000,"cache_ttl_seconds":60}`))
	reqCreate.Header.Set("Authorization", "Bearer super-secret-admin")
	r.ServeHTTP(wCreate, reqCreate)
	require.Equal(t, http.StatusCreated, wCreate.Code)
	var tenant domain.Tenant
	require.NoError(t, json.Unmarshal(wCreate.Body.Bytes(), &tenant))

	wDup := httptest.NewRecorder()
	reqDup := httptest.NewRequest(http.MethodPost, "/admin/tenants", bytes.NewBufferString(`{"name":"team-a","monthly_token_quota":1000}`))
	reqDup.Header.Set("Authorization", "Bearer super-secret-admin")
	r.ServeHTTP(wDup, reqDup)
	require.Equal(t, http.StatusConflict, wDup.Code)

	// Issue API key -> 201 with raw key once.
	wKey := httptest.NewRecorder()
	reqKey := httptest.NewRequest(http.MethodPost, "/admin/tenants/"+tenant.ID+"/keys", nil)
	reqKey.Header.Set("Authorization", "Bearer super-secret-admin")
	r.ServeHTTP(wKey, reqKey)
	require.Equal(t, http.StatusCreated, wKey.Code)
	var created domain.CreatedAPIKey
	require.NoError(t, json.Unmarshal(wKey.Body.Bytes(), &created))
	require.Contains(t, created.Key, "gw_")

	// Valid key reaches Fake provider -> 200 with X-Request-ID.
	chatBody := `{"model":"chat-fake","messages":[{"role":"user","content":"Hello gateway"}]}`
	wChat := httptest.NewRecorder()
	reqChat := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewBufferString(chatBody))
	reqChat.Header.Set("Authorization", "Bearer "+created.Key)
	r.ServeHTTP(wChat, reqChat)
	require.Equal(t, http.StatusOK, wChat.Code)
	require.NotEmpty(t, wChat.Header().Get("X-Request-ID"))
	require.Equal(t, "MISS", wChat.Header().Get("X-Cache"))
	var chatResp domain.ChatResponse
	require.NoError(t, json.Unmarshal(wChat.Body.Bytes(), &chatResp))
	require.Equal(t, "fake", chatResp.Provider)
	require.Contains(t, chatResp.Content, "Hello gateway")

	// Unknown key -> 401.
	wBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewBufferString(chatBody))
	reqBad.Header.Set("Authorization", "Bearer gw_nonexistent_key_12345")
	r.ServeHTTP(wBad, reqBad)
	require.Equal(t, http.StatusUnauthorized, wBad.Code)

	// Revoke key -> 204, then same key returns 401 with identical body as unknown key.
	wRev := httptest.NewRecorder()
	reqRev := httptest.NewRequest(http.MethodDelete, "/admin/keys/"+created.ID, nil)
	reqRev.Header.Set("Authorization", "Bearer super-secret-admin")
	r.ServeHTTP(wRev, reqRev)
	require.Equal(t, http.StatusNoContent, wRev.Code)

	wRevoked := httptest.NewRecorder()
	reqRevoked := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewBufferString(chatBody))
	reqRevoked.Header.Set("Authorization", "Bearer "+created.Key)
	r.ServeHTTP(wRevoked, reqRevoked)
	require.Equal(t, http.StatusUnauthorized, wRevoked.Code)
	require.Equal(t, wBad.Body.String(), wRevoked.Body.String())
}

func TestGateway_MetricsAuthAndSlogRedaction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	repo := newMemTenantRepo()
	adminUC := usecases.NewAdminUsecase(repo)
	metrics := infrastructure.NewPrometheusMetrics()
	chatUC := usecases.NewChatUsecase(memAliasRepo{}, repo, nil, nil, nil, nil, metrics, map[string]domain.LLMClient{
		"fake": infrastructure.NewFakeClient(),
	}, usecases.ChatConfig{MaxOutputTokens: 1024})

	adminCtrl := NewAdminController(adminUC)
	chatCtrl := NewChatController(chatUC)

	r := gin.New()
	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.RequestLoggerMiddleware(logger))
	r.GET("/metrics", middleware.AdminAuthMiddleware("super-secret-admin"), gin.WrapH(metrics.Handler()))

	tenant, err := adminUC.CreateTenant(context.Background(), "obs-team", 10000, 0)
	require.NoError(t, err)
	created, err := adminUC.CreateAPIKey(context.Background(), tenant.ID)
	require.NoError(t, err)

	v1 := r.Group("/v1")
	v1.Use(middleware.APIKeyAuthMiddleware(adminUC))
	v1.POST("/chat", chatCtrl.Chat)
	_ = adminCtrl

	secretPrompt := "TOP_SECRET_PROMPT_STRING"
	wChat := httptest.NewRecorder()
	reqChat := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewBufferString(`{"model":"chat-fake","messages":[{"role":"user","content":"`+secretPrompt+`"}]}`))
	reqChat.Header.Set("Authorization", "Bearer "+created.Key)
	r.ServeHTTP(wChat, reqChat)
	require.Equal(t, http.StatusOK, wChat.Code)
	reqID := wChat.Header().Get("X-Request-ID")

	// /metrics requires ADMIN_TOKEN.
	wUnauth := httptest.NewRecorder()
	r.ServeHTTP(wUnauth, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusUnauthorized, wUnauth.Code)

	wMet := httptest.NewRecorder()
	reqMet := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqMet.Header.Set("Authorization", "Bearer super-secret-admin")
	r.ServeHTTP(wMet, reqMet)
	require.Equal(t, http.StatusOK, wMet.Code)
	require.Contains(t, wMet.Body.String(), "llmgateway_requests_total")

	// Structured JSON logs include request_id and never leak secrets or prompts (FR-37, FR-38).
	logs := logBuf.String()
	require.Contains(t, logs, reqID)
	require.NotContains(t, logs, created.Key)
	require.NotContains(t, logs, "super-secret-admin")
	require.NotContains(t, logs, secretPrompt)
}
