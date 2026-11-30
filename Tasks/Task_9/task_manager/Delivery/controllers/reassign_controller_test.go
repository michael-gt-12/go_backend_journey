package controllers_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"task_manager/Delivery/controllers"
	"task_manager/Domain"
	"task_manager/Mocks"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
)

type ReassignControllerSuite struct {
	suite.Suite
	uc     *Mocks.ReassignUsecaseMock
	router *gin.Engine
}

func (s *ReassignControllerSuite) SetupTest() {
	gin.SetMode(gin.TestMode)
	s.uc = new(Mocks.ReassignUsecaseMock)
	s.router = gin.New()
	// Fake auth middleware: the role comes from a test header.
	s.router.POST("/tasks/reassign",
		func(c *gin.Context) { c.Set("role", c.GetHeader("X-Test-Role")) },
		controllers.ReassignHandler(s.uc))
}

func (s *ReassignControllerSuite) do(body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/tasks/reassign", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Role", "admin")
	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, req)
	return w
}

const okBody = `{"from_user_id":"a","to_user_id":"b"}`

func (s *ReassignControllerSuite) TestSuccess() {
	s.uc.On("ReassignTasks", mock.Anything, "admin", "a", "b").Return(3, nil).Once()

	w := s.do(okBody)

	s.Equal(http.StatusOK, w.Code)
	s.JSONEq(`{"moved":3}`, w.Body.String())
	s.uc.AssertExpectations(s.T())
}

func (s *ReassignControllerSuite) TestBadBodyReturns400AndSkipsUsecase() {
	for _, body := range []string{``, `not json`, `{}`, `{"from_user_id":"a"}`} {
		w := s.do(body)
		s.Equal(http.StatusBadRequest, w.Code, body)
	}
	s.uc.AssertNotCalled(s.T(), "ReassignTasks", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func (s *ReassignControllerSuite) TestUsecaseErrorsAreMappedToStatusCodes() {
	tests := []struct {
		name   string
		err    error
		status int
	}{
		{"forbidden", Domain.ErrReassignForbidden, http.StatusForbidden},
		{"invalid id", Domain.ErrReassignInvalidID, http.StatusBadRequest},
		{"same user", Domain.ErrReassignSameUser, http.StatusBadRequest},
		{"user not found", Domain.ErrReassignUserNotFound, http.StatusNotFound},
		{"unexpected", errors.New("pq: syntax error at or near SELECT"), http.StatusInternalServerError},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			s.SetupTest()
			s.uc.On("ReassignTasks", mock.Anything, "admin", "a", "b").Return(0, tc.err).Once()

			w := s.do(okBody)

			s.Equal(tc.status, w.Code)
			if tc.status == http.StatusInternalServerError {
				s.NotContains(w.Body.String(), "syntax error") // no SQL leaked
			}
		})
	}
}

func TestReassignControllerSuite(t *testing.T) {
	suite.Run(t, new(ReassignControllerSuite))
}
