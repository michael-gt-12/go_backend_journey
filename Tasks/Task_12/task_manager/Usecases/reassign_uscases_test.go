package Usecases_test

import (
	"context"
	"errors"
	"testing"

	"task_manager/Domain"
	"task_manager/Mocks"
	"task_manager/Usecases"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
)

const (
	userA = "11111111-1111-1111-1111-111111111111"
	userB = "22222222-2222-2222-2222-222222222222"
)

type ReassignUsecaseSuite struct {
	suite.Suite
	repo *Mocks.TaskReassignerMock
	uc   Usecases.ReassignUsecase
}

func (s *ReassignUsecaseSuite) SetupTest() {
	s.repo = new(Mocks.TaskReassignerMock)
	s.uc = Usecases.NewReassignUsecase(s.repo)
}

func (s *ReassignUsecaseSuite) TestRulesRejectedBeforeRepository() {
	tests := []struct {
		name string
		role string
		from string
		to   string
		want error
	}{
		{"non-admin is forbidden", "user", userA, userB, Domain.ErrReassignForbidden},
		{"empty role is forbidden", "", userA, userB, Domain.ErrReassignForbidden},
		{"invalid from id", "admin", "not-a-uuid", userB, Domain.ErrReassignInvalidID},
		{"invalid to id", "admin", userA, "123", Domain.ErrReassignInvalidID},
		{"empty ids", "admin", "", "", Domain.ErrReassignInvalidID},
		{"same user", "admin", userA, userA, Domain.ErrReassignSameUser},
		{"same user, different letter case", "admin", "AAAAAAAA-1111-1111-1111-111111111111", "aaaaaaaa-1111-1111-1111-111111111111", Domain.ErrReassignSameUser},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			s.SetupTest()
			moved, err := s.uc.ReassignTasks(context.Background(), tc.role, tc.from, tc.to)
			s.ErrorIs(err, tc.want)
			s.Equal(0, moved)
			s.repo.AssertNotCalled(s.T(), "Reassign", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func (s *ReassignUsecaseSuite) TestSuccessReturnsNumberMoved() {
	s.repo.On("Reassign", mock.Anything, userA, userB).Return(3, nil).Once()

	moved, err := s.uc.ReassignTasks(context.Background(), "admin", userA, userB)

	s.NoError(err)
	s.Equal(3, moved)
	s.repo.AssertExpectations(s.T())
}

func (s *ReassignUsecaseSuite) TestTrimsWhitespaceAroundIDs() {
	s.repo.On("Reassign", mock.Anything, userA, userB).Return(0, nil).Once()

	_, err := s.uc.ReassignTasks(context.Background(), "admin", "  "+userA+" ", userB+"\n")

	s.NoError(err)
	s.repo.AssertExpectations(s.T())
}

func (s *ReassignUsecaseSuite) TestRepositoryErrorsArePropagated() {
	tests := []struct {
		name string
		err  error
	}{
		{"user not found", Domain.ErrReassignUserNotFound},
		{"database failure", errors.New("connection reset")},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			s.SetupTest()
			s.repo.On("Reassign", mock.Anything, userA, userB).Return(0, tc.err).Once()

			moved, err := s.uc.ReassignTasks(context.Background(), "admin", userA, userB)

			s.ErrorIs(err, tc.err)
			s.Equal(0, moved)
			s.repo.AssertExpectations(s.T())
		})
	}
}

func TestReassignUsecaseSuite(t *testing.T) {
	suite.Run(t, new(ReassignUsecaseSuite))
}
