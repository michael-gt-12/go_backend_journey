package Mocks

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// TaskReassignerMock mocks Repositories.TaskReassigner.
type TaskReassignerMock struct {
	mock.Mock
}

func (m *TaskReassignerMock) Reassign(ctx context.Context, fromUserID, toUserID string) (int, error) {
	args := m.Called(ctx, fromUserID, toUserID)
	return args.Int(0), args.Error(1)
}
