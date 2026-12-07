package Mocks

import (
	"context"
	"time"

	"github.com/stretchr/testify/mock"
)

// RefreshTokenRepositoryMock is a testify mock for Repositories.RefreshTokenRepository.
type RefreshTokenRepositoryMock struct {
	mock.Mock
}

func (m *RefreshTokenRepositoryMock) Save(ctx context.Context, token, userID string, ttl time.Duration) error {
	return m.Called(ctx, token, userID, ttl).Error(0)
}

func (m *RefreshTokenRepositoryMock) Consume(ctx context.Context, token string) (string, error) {
	a := m.Called(ctx, token)
	return a.String(0), a.Error(1)
}

func (m *RefreshTokenRepositoryMock) Delete(ctx context.Context, token string) error {
	return m.Called(ctx, token).Error(0)
}
