package Repositories

import "context"

// TaskReassigner is implemented only by the Postgres task repository.
// It is a separate, narrow interface so the Mongo repository, the existing
// TaskRepository mock and the cached decorator (Day 37) do not have to change.
type TaskReassigner interface {
	// Reassign moves every task owned by fromUserID to toUserID inside ONE
	// transaction and returns how many tasks were moved.
	Reassign(ctx context.Context, fromUserID, toUserID string) (moved int, err error)
}
