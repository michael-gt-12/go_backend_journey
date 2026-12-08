package Usecases

import (
	"context"
	"regexp"
	"strings"

	"task_manager/Domain"
	"task_manager/Repositories"
)

var reassignUUIDPattern = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ReassignUsecase holds the business rules of POST /tasks/reassign.
type ReassignUsecase interface {
	ReassignTasks(ctx context.Context, callerRole, fromUserID, toUserID string) (moved int, err error)
}

type reassignUsecase struct {
	repo Repositories.TaskReassigner
}

// NewReassignUsecase builds the usecase on top of a repository that can
// reassign tasks (the Postgres one).
func NewReassignUsecase(repo Repositories.TaskReassigner) ReassignUsecase {
	return &reassignUsecase{repo: repo}
}

// ReassignTasks enforces: admin only, valid ids, different users. The
// atomic move itself (and "both users exist") is done by the repository.
func (u *reassignUsecase) ReassignTasks(ctx context.Context, callerRole, fromUserID, toUserID string) (int, error) {
	if callerRole != "admin" {
		return 0, Domain.ErrReassignForbidden
	}

	fromUserID = strings.TrimSpace(fromUserID)
	toUserID = strings.TrimSpace(toUserID)

	if !reassignUUIDPattern.MatchString(fromUserID) || !reassignUUIDPattern.MatchString(toUserID) {
		return 0, Domain.ErrReassignInvalidID
	}
	if strings.EqualFold(fromUserID, toUserID) {
		return 0, Domain.ErrReassignSameUser
	}

	return u.repo.Reassign(ctx, fromUserID, toUserID)
}
