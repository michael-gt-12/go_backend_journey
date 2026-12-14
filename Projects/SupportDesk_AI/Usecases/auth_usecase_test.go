package usecases

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
)

type memoryAuthRepo struct {
	mu     sync.Mutex
	users  map[string]domain.User
	byID   map[string]domain.User
	tokens map[string]domain.RefreshToken
	nextID int
}

func newMemoryAuthRepo() *memoryAuthRepo {
	return &memoryAuthRepo{
		users:  make(map[string]domain.User),
		byID:   make(map[string]domain.User),
		tokens: make(map[string]domain.RefreshToken),
	}
}

func (r *memoryAuthRepo) CountUsers(_ context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.users)), nil
}

func (r *memoryAuthRepo) RegisterUser(_ context.Context, username, passwordHash string, isAdminCaller bool) (domain.User, error) {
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
	u := domain.User{
		ID:           "usr_" + strconv.Itoa(r.nextID),
		Username:     username,
		PasswordHash: passwordHash,
		Role:         role,
		CreatedAt:    time.Now(),
	}
	r.users[username] = u
	r.byID[u.ID] = u
	return u, nil
}

func (r *memoryAuthRepo) GetUserByUsername(_ context.Context, username string) (domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[username]
	if !ok {
		return domain.User{}, domain.ErrInvalidCredentials
	}
	return u, nil
}

func (r *memoryAuthRepo) SaveRefreshToken(_ context.Context, token domain.RefreshToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tokens[token.TokenHash] = token
	return nil
}

func (r *memoryAuthRepo) RotateRefreshToken(_ context.Context, oldHash string, newToken domain.RefreshToken, now time.Time) (domain.User, error) {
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

	user, ok := r.byID[old.UserID]
	if !ok {
		return domain.User{}, domain.ErrInvalidRefreshToken
	}
	newToken.UserID = user.ID
	r.tokens[newToken.TokenHash] = newToken
	return user, nil
}

func (r *memoryAuthRepo) DeleteRefreshToken(_ context.Context, tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.tokens, tokenHash)
	return nil
}

func newTestAuthUsecase(t *testing.T) AuthUsecase {
	t.Helper()
	repo := newMemoryAuthRepo()
	hasher := infrastructure.NewBcryptHasher()
	tokens, err := infrastructure.NewJWTService("test-jwt-secret", 15*time.Minute)
	require.NoError(t, err)
	return NewAuthUsecase(repo, hasher, tokens, 7*24*time.Hour, 2*time.Second)
}

func TestAuthUsecase_RegisterRulesAndLoginRefreshLogout(t *testing.T) {
	uc := newTestAuthUsecase(t)
	ctx := context.Background()

	// First user can register without caller and becomes admin (FR-2).
	admin, err := uc.Register(ctx, "alice", "password123", nil)
	require.NoError(t, err)
	require.Equal(t, domain.RoleAdmin, admin.Role)

	// Second user without caller -> 401 ErrUnauthorized.
	_, err = uc.Register(ctx, "bob", "password123", nil)
	require.ErrorIs(t, err, domain.ErrUnauthorized)

	// Duplicate username by admin -> 409 ErrDuplicateUsername.
	adminClaims := &domain.AccessClaims{UserID: admin.ID, Username: admin.Username, Role: domain.RoleAdmin}
	_, err = uc.Register(ctx, "alice", "password123", adminClaims)
	require.ErrorIs(t, err, domain.ErrDuplicateUsername)

	// Admin registers an agent -> role = agent.
	agent, err := uc.Register(ctx, "bob", "password123", adminClaims)
	require.NoError(t, err)
	require.Equal(t, domain.RoleAgent, agent.Role)

	// Agent cannot register another user -> 403 ErrForbidden.
	agentClaims := &domain.AccessClaims{UserID: agent.ID, Username: agent.Username, Role: domain.RoleAgent}
	_, err = uc.Register(ctx, "charlie", "password123", agentClaims)
	require.ErrorIs(t, err, domain.ErrForbidden)

	// Login with wrong password -> ErrInvalidCredentials.
	_, err = uc.Login(ctx, "bob", "wrongpass")
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)

	// Login success -> tokens.
	tokens, err := uc.Login(ctx, "bob", "password123")
	require.NoError(t, err)
	require.NotEmpty(t, tokens.AccessToken)
	require.NotEmpty(t, tokens.RefreshToken)
	require.Equal(t, int64(900), tokens.ExpiresIn)

	// Refresh rotates token once.
	rotated, err := uc.Refresh(ctx, tokens.RefreshToken)
	require.NoError(t, err)
	require.NotEqual(t, tokens.RefreshToken, rotated.RefreshToken)

	// Reusing old refresh token fails (FR-36).
	_, err = uc.Refresh(ctx, tokens.RefreshToken)
	require.ErrorIs(t, err, domain.ErrInvalidRefreshToken)

	// Logout deletes current refresh token and is idempotent (FR-37).
	require.NoError(t, uc.Logout(ctx, rotated.RefreshToken))
	require.NoError(t, uc.Logout(ctx, rotated.RefreshToken))

	// Refresh after logout fails.
	_, err = uc.Refresh(ctx, rotated.RefreshToken)
	require.ErrorIs(t, err, domain.ErrInvalidRefreshToken)
}
