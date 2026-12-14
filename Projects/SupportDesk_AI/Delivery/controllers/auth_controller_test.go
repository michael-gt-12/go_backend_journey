package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
	usecases "supportdesk_ai/Usecases"
)

type stubAuthRepo struct {
	mu     sync.Mutex
	users  map[string]domain.User
	byID   map[string]domain.User
	tokens map[string]domain.RefreshToken
	nextID int
}

func newStubAuthRepo() *stubAuthRepo {
	return &stubAuthRepo{
		users:  make(map[string]domain.User),
		byID:   make(map[string]domain.User),
		tokens: make(map[string]domain.RefreshToken),
	}
}

func (r *stubAuthRepo) CountUsers(_ context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.users)), nil
}

func (r *stubAuthRepo) RegisterUser(_ context.Context, username, passwordHash string, isAdminCaller bool) (domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.users[username]; exists {
		return domain.User{}, domain.ErrDuplicateUsername
	}
	role := domain.RoleAgent
	if len(r.users) == 0 {
		role = domain.RoleAdmin
	} else if !isAdminCaller {
		return domain.User{}, domain.ErrForbidden
	}
	r.nextID++
	u := domain.User{ID: "usr_" + strconv.Itoa(r.nextID), Username: username, PasswordHash: passwordHash, Role: role}
	r.users[username] = u
	r.byID[u.ID] = u
	return u, nil
}

func (r *stubAuthRepo) GetUserByUsername(_ context.Context, username string) (domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[username]
	if !ok {
		return domain.User{}, domain.ErrInvalidCredentials
	}
	return u, nil
}

func (r *stubAuthRepo) SaveRefreshToken(_ context.Context, token domain.RefreshToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tokens[token.TokenHash] = token
	return nil
}

func (r *stubAuthRepo) RotateRefreshToken(_ context.Context, oldHash string, newToken domain.RefreshToken, now time.Time) (domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.tokens[oldHash]
	if !ok {
		return domain.User{}, domain.ErrInvalidRefreshToken
	}
	delete(r.tokens, oldHash)
	if !old.ExpiresAt.After(now) {
		return domain.User{}, domain.ErrInvalidRefreshToken
	}
	u := r.byID[old.UserID]
	newToken.UserID = u.ID
	r.tokens[newToken.TokenHash] = newToken
	return u, nil
}

func (r *stubAuthRepo) DeleteRefreshToken(_ context.Context, tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.tokens, tokenHash)
	return nil
}

func setupAuthTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	repo := newStubAuthRepo()
	hasher := infrastructure.NewBcryptHasher()
	tokens, err := infrastructure.NewJWTService("test-jwt-secret", 15*time.Minute)
	require.NoError(t, err)
	uc := usecases.NewAuthUsecase(repo, hasher, tokens, 7*24*time.Hour, 2*time.Second)
	ctrl := NewAuthController(uc, tokens)

	r := gin.New()
	r.POST("/register", ctrl.Register)
	r.POST("/login", ctrl.Login)
	r.POST("/refresh", ctrl.Refresh)
	r.POST("/logout", ctrl.Logout)
	return r
}

func TestAuthController_FullLifecycle(t *testing.T) {
	r := setupAuthTestRouter(t)

	// 1. First user registers -> 201 admin.
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"admin","password":"password123"}`))
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
	var regResp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &regResp))
	require.Equal(t, "admin", regResp["role"])

	// 2. Unauthenticated second registration -> 401.
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"agent1","password":"password123"}`))
	r.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusUnauthorized, w2.Code)

	// 3. Login with wrong password -> 401.
	wBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{"username":"admin","password":"wrong"}`))
	r.ServeHTTP(wBad, reqBad)
	require.Equal(t, http.StatusUnauthorized, wBad.Code)

	// 4. Login as admin -> 200 tokens.
	wLogin := httptest.NewRecorder()
	reqLogin := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{"username":"admin","password":"password123"}`))
	r.ServeHTTP(wLogin, reqLogin)
	require.Equal(t, http.StatusOK, wLogin.Code)
	var loginTokens domain.AuthTokens
	require.NoError(t, json.Unmarshal(wLogin.Body.Bytes(), &loginTokens))
	require.NotEmpty(t, loginTokens.AccessToken)
	require.NotEmpty(t, loginTokens.RefreshToken)

	// 5. Admin registers agent -> 201 agent.
	wAgent := httptest.NewRecorder()
	reqAgent := httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"agent1","password":"password123"}`))
	reqAgent.Header.Set("Authorization", "Bearer "+loginTokens.AccessToken)
	r.ServeHTTP(wAgent, reqAgent)
	require.Equal(t, http.StatusCreated, wAgent.Code)

	// 6. Duplicate username -> 409.
	wDup := httptest.NewRecorder()
	reqDup := httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"agent1","password":"password123"}`))
	reqDup.Header.Set("Authorization", "Bearer "+loginTokens.AccessToken)
	r.ServeHTTP(wDup, reqDup)
	require.Equal(t, http.StatusConflict, wDup.Code)

	// 7. Refresh rotates token -> 200, old token rejected -> 401.
	wRef := httptest.NewRecorder()
	reqRef := httptest.NewRequest(http.MethodPost, "/refresh", bytes.NewBufferString(`{"refresh_token":"`+loginTokens.RefreshToken+`"}`))
	r.ServeHTTP(wRef, reqRef)
	require.Equal(t, http.StatusOK, wRef.Code)
	var rotated domain.AuthTokens
	require.NoError(t, json.Unmarshal(wRef.Body.Bytes(), &rotated))

	wReuse := httptest.NewRecorder()
	reqReuse := httptest.NewRequest(http.MethodPost, "/refresh", bytes.NewBufferString(`{"refresh_token":"`+loginTokens.RefreshToken+`"}`))
	r.ServeHTTP(wReuse, reqReuse)
	require.Equal(t, http.StatusUnauthorized, wReuse.Code)

	// 8. Logout -> 204 (and idempotent second logout -> 204), refresh after logout -> 401.
	wOut := httptest.NewRecorder()
	reqOut := httptest.NewRequest(http.MethodPost, "/logout", bytes.NewBufferString(`{"refresh_token":"`+rotated.RefreshToken+`"}`))
	r.ServeHTTP(wOut, reqOut)
	require.Equal(t, http.StatusNoContent, wOut.Code)

	wOut2 := httptest.NewRecorder()
	reqOut2 := httptest.NewRequest(http.MethodPost, "/logout", bytes.NewBufferString(`{"refresh_token":"`+rotated.RefreshToken+`"}`))
	r.ServeHTTP(wOut2, reqOut2)
	require.Equal(t, http.StatusNoContent, wOut2.Code)

	wAfterOut := httptest.NewRecorder()
	reqAfterOut := httptest.NewRequest(http.MethodPost, "/refresh", bytes.NewBufferString(`{"refresh_token":"`+rotated.RefreshToken+`"}`))
	r.ServeHTTP(wAfterOut, reqAfterOut)
	require.Equal(t, http.StatusUnauthorized, wAfterOut.Code)
}
