package Repositories

import (
	"context"
	"errors"

	"task_manager/Domain"

	"github.com/jackc/pgx/v5"
)

// txStarter is satisfied by *pgxpool.Pool (and by *pgx.Conn). Using a tiny
// interface keeps reassignTasks easy to test.
type txStarter interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// reassignTasks is the whole "move tasks from user A to user B" operation in a
// single transaction:
//
//  1. verify both users exist (FOR SHARE stops them being deleted mid-way)
//  2. move every task of A to B
//  3. commit
//
// If ANY step fails, the deferred Rollback undoes everything (after a
// successful Commit the Rollback is a harmless no-op).
//
// afterMove is a test seam: tests pass a function that returns an error to
// simulate "a later step failed" and prove the UPDATE is rolled back.
// Production code passes nil.
func reassignTasks(ctx context.Context, db txStarter, fromUserID, toUserID string, afterMove func() error) (int, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, id := range []string{fromUserID, toUserID} {
		var found int
		err := tx.QueryRow(ctx, `SELECT 1 FROM users WHERE id = $1 FOR SHARE`, id).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, Domain.ErrReassignUserNotFound
		}
		if err != nil {
			return 0, err
		}
	}

	tag, err := tx.Exec(ctx,
		`UPDATE tasks SET user_id = $2, updated_at = now() WHERE user_id = $1`,
		fromUserID, toUserID)
	if err != nil {
		return 0, err
	}

	if afterMove != nil {
		if err := afterMove(); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

/*
PASTE THIS METHOD into your existing Postgres task repository file
(Repositories/task_repository_postgres.go). Rename the receiver type and the
pool field if yours are called something else.

	// Reassign implements TaskReassigner.
	func (r *PostgresTaskRepository) Reassign(ctx context.Context, fromUserID, toUserID string) (int, error) {
		return reassignTasks(ctx, r.pool, fromUserID, toUserID, nil)
	}
*/
