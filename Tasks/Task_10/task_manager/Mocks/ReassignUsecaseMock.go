package Mocks

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// ReassignUsecaseMock mocks Usecases.ReassignUsecase.
type ReassignUsecaseMock struct {
	mock.Mock
}

func (m *ReassignUsecaseMock) ReassignTasks(ctx context.Context, callerRole, fromUserID, toUserID string) (int, error) {
	args := m.Called(ctx, callerRole, fromUserID, toUserID)
	return args.Int(0), args.Error(1)
}
