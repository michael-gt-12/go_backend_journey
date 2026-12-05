package Repositories

import (
	"context"
	"log"
	"time"

	"task_manager/Domain"
)

func versionKey(userID string) string { return "tasks:ver:" + userID }
func taskKey(id string) string        { return "task:" + id }

// invalidate deletes the cached tasks and bumps the list version of each owner.
// Failures are only logged: the database write already succeeded, and the TTL
// limits how long stale data can live.
func invalidate(ctx context.Context, c cache, taskIDs []string, ownerIDs ...string) {
	// Still invalidate if the client disconnects right after the write.
	ctx = context.WithoutCancel(ctx)

	keys := make([]string, 0, len(taskIDs))
	for _, id := range taskIDs {
		keys = append(keys, taskKey(id))
	}
	if len(keys) > 0 {
		if err := c.Delete(ctx, keys...); err != nil {
			log.Printf("warning: cache delete failed: %v", err)
		}
	}
	for _, owner := range ownerIDs {
		if owner == "" {
			continue
		}
		if _, err := c.Incr(ctx, versionKey(owner)); err != nil {
			log.Printf("warning: cache version bump failed: %v", err)
		}
	}
}

func (r *cachedTaskRepository) Create(ctx context.Context, task Domain.Task) (Domain.Task, error) {
	created, err := r.TaskRepository.Create(ctx, task)
	if err != nil {
		return Domain.Task{}, err
	}
	invalidate(ctx, r.cache, nil, created.OwnerID)
	return created, nil
}

func (r *cachedTaskRepository) Update(ctx context.Context, id string, task Domain.Task) (Domain.Task, error) {
	updated, err := r.TaskRepository.Update(ctx, id, task)
	if err != nil {
		return Domain.Task{}, err
	}
	invalidate(ctx, r.cache, []string{id}, updated.OwnerID)
	return updated, nil
}

func (r *cachedTaskRepository) Delete(ctx context.Context, id string) error {
	// Read the owner first: after the delete the row is gone.
	task, err := r.TaskRepository.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := r.TaskRepository.Delete(ctx, id); err != nil {
		return err
	}
	invalidate(ctx, r.cache, []string{id}, task.OwnerID)
	return nil
}

func (r *cachedTaskRepository) ClaimDueTasks(ctx context.Context, dueBefore time.Time, limit int) ([]Domain.Task, error) {
	tasks, err := r.TaskRepository.ClaimDueTasks(ctx, dueBefore, limit)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		invalidate(ctx, r.cache, []string{t.ID}, t.OwnerID)
	}
	return tasks, nil
}

func (r *cachedTaskRepository) SetReminderStatus(ctx context.Context, id string, status string) error {
	if err := r.TaskRepository.SetReminderStatus(ctx, id, status); err != nil {
		return err
	}
	task, err := r.TaskRepository.GetByID(ctx, id)
	if err != nil {
		log.Printf("warning: cache invalidation for task %s skipped: %v", id, err)
		invalidate(ctx, r.cache, []string{id})
		return nil
	}
	invalidate(ctx, r.cache, []string{id}, task.OwnerID)
	return nil
}

type cachedTaskReassigner struct {
	next  TaskReassigner
	tasks TaskRepository // uncached, used to find the affected task ids
	cache cache
}

// NewCachedTaskReassigner invalidates both users' caches after a reassign.
func NewCachedTaskReassigner(next TaskReassigner, tasks TaskRepository, c cache) TaskReassigner {
	return &cachedTaskReassigner{next: next, tasks: tasks, cache: c}
}

func (r *cachedTaskReassigner) Reassign(ctx context.Context, fromUserID, toUserID string) (int, error) {
	// Collect the ids BEFORE the move, while they still belong to fromUserID.
	ids, err := r.taskIDs(ctx, fromUserID)
	if err != nil {
		// Don't block the reassign; stale task:{id} entries expire with the TTL.
		log.Printf("warning: could not list tasks to invalidate: %v", err)
	}
	moved, err := r.next.Reassign(ctx, fromUserID, toUserID)
	if err != nil {
		return 0, err
	}
	invalidate(ctx, r.cache, ids, fromUserID, toUserID)
	return moved, nil
}

func (r *cachedTaskReassigner) taskIDs(ctx context.Context, ownerID string) ([]string, error) {
	var ids []string
	for page := 1; ; page++ {
		tasks, total, err := r.tasks.List(ctx, TaskFilter{OwnerID: ownerID, Page: page, Limit: 100})
		if err != nil {
			return ids, err
		}
		for _, t := range tasks {
			ids = append(ids, t.ID)
		}
		if len(tasks) == 0 || len(ids) >= total {
			return ids, nil
		}
	}
}
