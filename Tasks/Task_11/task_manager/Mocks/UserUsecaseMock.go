package Mocks

import (
	"context"

	"github.com/stretchr/testify/mock"

	"task_manager/Domain"
)

// UserUsecaseMock is a testify mock for Usecases.UserUsecase.
type UserUsecaseMock struct {
	mock.Mock
}

func (m *UserUsecaseMock) Register(ctx context.Context, username, password string) (Domain.User, error) {
	a := m.Called(ctx, username, password)
	return a.Get(0).(Domain.User), a.Error(1)
}

func (m *UserUsecaseMock) Login(ctx context.Context, username, password string) (Domain.TokenPair, error) {
	a := m.Called(ctx, username, password)
	return a.Get(0).(Domain.TokenPair), a.Error(1)
}

func (m *UserUsecaseMock) Refresh(ctx context.Context, refreshToken string) (Domain.TokenPair, error) {
	a := m.Called(ctx, refreshToken)
	return a.Get(0).(Domain.TokenPair), a.Error(1)
}

func (m *UserUsecaseMock) Logout(ctx context.Context, refreshToken string) error {
	return m.Called(ctx, refreshToken).Error(0)
}

func (m *UserUsecaseMock) Promote(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}
