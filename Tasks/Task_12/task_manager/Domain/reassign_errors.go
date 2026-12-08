package Domain

import "errors"

// Errors used by the "reassign tasks" feature (Task 9, Day 33).
var (
	ErrReassignForbidden    = errors.New("only admins can reassign tasks")
	ErrReassignInvalidID    = errors.New("invalid user id")
	ErrReassignSameUser     = errors.New("source and target user must be different")
	ErrReassignUserNotFound = errors.New("user not found")
)
