package Usecases_test

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"task_manager/Domain"
	"task_manager/Mocks"
	"task_manager/Repositories"
	"task_manager/Usecases"
)

// TestRefreshFlowWithMiniredis runs the real usecase against the real Redis
// repository (on miniredis). Only the user database, password check and JWT
// signing are mocked. It walks through the whole session lifecycle.
func TestRefreshFlowWithMiniredis(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	ctx := t.Context()
	user := Domain.User{ID: "u1", Username: "bob", Password: "hashed", Role: Domain.RoleUser}

	users := new(Mocks.UserRepositoryMock)
	users.On("GetByUsername", ctx, "bob").Return(user, nil)
	users.On("GetByID", ctx, "u1").Return(user, nil)
	passwords := new(passwordMock)
	passwords.On("Compare", "hashed", "secret1").Return(true)
	tokens := new(tokenMock)
	tokens.On("Generate", user).Return("jwt", nil)

	uc := Usecases.NewUserUsecase(users, passwords, tokens,
		Repositories.NewRedisRefreshTokenRepository(client), refreshTTL)

	// 1. Login stores exactly one refresh token.
	login, err := uc.Login(ctx, "bob", "secret1")
	require.NoError(t, err)
	assert.Len(t, mr.Keys(), 1)

	// 2. Refresh rotates: new token issued, old one deleted.
	rotated, err := uc.Refresh(ctx, login.RefreshToken)
	require.NoError(t, err)
	assert.NotEqual(t, login.RefreshToken, rotated.RefreshToken)
	assert.Len(t, mr.Keys(), 1, "old token must be gone, only the new one left")

	// 3. Replaying the old token fails (this is the whole point of rotation).
	_, err = uc.Refresh(ctx, login.RefreshToken)
	assert.ErrorIs(t, err, Domain.ErrInvalidToken)

	// 4. Logout deletes the current token; it can't be refreshed afterwards.
	require.NoError(t, uc.Logout(ctx, rotated.RefreshToken))
	_, err = uc.Refresh(ctx, rotated.RefreshToken)
	assert.ErrorIs(t, err, Domain.ErrInvalidToken)
	assert.Empty(t, mr.Keys())

	// 5. A token that is never used expires after REFRESH_TOKEN_TTL.
	fresh, err := uc.Login(ctx, "bob", "secret1")
	require.NoError(t, err)
	mr.FastForward(refreshTTL + time.Second)
	_, err = uc.Refresh(ctx, fresh.RefreshToken)
	assert.ErrorIs(t, err, Domain.ErrInvalidToken)
	assert.Empty(t, mr.Keys())
}
