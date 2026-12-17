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

	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
	usecases "docuask/Usecases"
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

func (r *stubAuthRepo) RegisterUserWithWorkspace(_ context.Context, username, passwordHash string) (domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.users[username]; exists {
		return domain.User{}, domain.ErrDuplicateUsername
	}
	r.nextID++
	id := strconv.Itoa(r.nextID)
	u := domain.User{
		ID:           "usr_" + id,
		WorkspaceID:  "ws_" + id,
		Username:     username,
		PasswordHash: passwordHash,
		Role:         domain.RoleOwner,
	}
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

func TestAuthController_Lifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newStubAuthRepo()
	tokens, err := infrastructure.NewJWTService("test-jwt-secret", 15*time.Minute)
	require.NoError(t, err)
	uc := usecases.NewAuthUsecase(repo, infrastructure.NewBcryptHasher(), tokens, 7*24*time.Hour, 2*time.Second)
	ctrl := NewAuthController(uc)

	r := gin.New()
	r.POST("/register", ctrl.Register)
	r.POST("/login", ctrl.Login)
	r.POST("/refresh", ctrl.Refresh)
	r.POST("/logout", ctrl.Logout)

	// 1. Register -> 201 with workspace_id & owner role.
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"alice","password":"password123"}`)))
	require.Equal(t, http.StatusCreated, w1.Code)
	var regResp map[string]string
	require.NoError(t, json.Unmarshal(w1.Body.Bytes(), &regResp))
	require.Equal(t, "owner", regResp["role"])
	require.NotEmpty(t, regResp["workspace_id"])

	// 2. Duplicate username -> 409.
	wDup := httptest.NewRecorder()
	r.ServeHTTP(wDup, httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"alice","password":"password123"}`)))
	require.Equal(t, http.StatusConflict, wDup.Code)

	// 3. Login -> 200 tokens.
	wLogin := httptest.NewRecorder()
	r.ServeHTTP(wLogin, httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{"username":"alice","password":"password123"}`)))
	require.Equal(t, http.StatusOK, wLogin.Code)
	var tok domain.AuthTokens
	require.NoError(t, json.Unmarshal(wLogin.Body.Bytes(), &tok))
	claims, err := tokens.ParseAccessToken(tok.AccessToken)
	require.NoError(t, err)
	require.Equal(t, regResp["workspace_id"], claims.WorkspaceID)

	// 4. Refresh rotates token, old token rejected.
	wRef := httptest.NewRecorder()
	r.ServeHTTP(wRef, httptest.NewRequest(http.MethodPost, "/refresh", bytes.NewBufferString(`{"refresh_token":"`+tok.RefreshToken+`"}`)))
	require.Equal(t, http.StatusOK, wRef.Code)
	var rot domain.AuthTokens
	require.NoError(t, json.Unmarshal(wRef.Body.Bytes(), &rot))

	wReuse := httptest.NewRecorder()
	r.ServeHTTP(wReuse, httptest.NewRequest(http.MethodPost, "/refresh", bytes.NewBufferString(`{"refresh_token":"`+tok.RefreshToken+`"}`)))
	require.Equal(t, http.StatusUnauthorized, wReuse.Code)

	// 5. Logout -> 204 idempotently.
	wOut := httptest.NewRecorder()
	r.ServeHTTP(wOut, httptest.NewRequest(http.MethodPost, "/logout", bytes.NewBufferString(`{"refresh_token":"`+rot.RefreshToken+`"}`)))
	require.Equal(t, http.StatusNoContent, wOut.Code)
}
