package Repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"task_manager/Domain"
)

const taskCacheTTL = 60 * time.Second

type cachedTaskRepository struct {
	TaskRepository // embedded: methods we don't override pass straight through
	cache          cache
}

// NewCachedTaskRepository wraps next with a cache-aside layer.
func NewCachedTaskRepository(next TaskRepository, cache cache) TaskRepository {
	return &cachedTaskRepository{TaskRepository: next, cache: cache}
}

// cachedList is what we store for a list query: the page plus the total count.
type cachedList struct {
	Tasks []Domain.Task `json:"tasks"`
	Total int           `json:"total"`
}

// GetByID serves a task from the cache, falling back to the wrapped repository.
func (r *cachedTaskRepository) GetByID(ctx context.Context, id string) (Domain.Task, error) {
	key := "task:" + id

	var cached Domain.Task
	if r.load(ctx, key, &cached) {
		return cached, nil
	}

	task, err := r.TaskRepository.GetByID(ctx, id)
	if err != nil {
		return Domain.Task{}, err
	}
	r.store(ctx, key, task)
	return task, nil
}

// List caches per-user pages. Admin lists (empty OwnerID) are never cached.
func (r *cachedTaskRepository) List(ctx context.Context, f TaskFilter) ([]Domain.Task, int, error) {
	f = f.Normalized()
	if f.OwnerID == "" {
		return r.TaskRepository.List(ctx, f)
	}

	version, found, err := r.cache.Get(ctx, "tasks:ver:"+f.OwnerID)
	if err != nil {
		// Without the version we can't build a safe key, so skip the cache.
		log.Printf("warning: cache version read failed: %v", err)
		return r.TaskRepository.List(ctx, f)
	}
	if !found {
		version = "0"
	}
	key := fmt.Sprintf("tasks:list:%s:v%s:status=%s:page=%d:limit=%d",
		f.OwnerID, version, f.Status, f.Page, f.Limit)

	var cached cachedList
	if r.load(ctx, key, &cached) {
		return cached.Tasks, cached.Total, nil
	}

	tasks, total, err := r.TaskRepository.List(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	r.store(ctx, key, cachedList{Tasks: tasks, Total: total})
	return tasks, total, nil
}

// load fills dest from the cache and reports whether it succeeded.
// Cache problems are logged and treated as a miss (fail-open).
func (r *cachedTaskRepository) load(ctx context.Context, key string, dest any) bool {
	value, found, err := r.cache.Get(ctx, key)
	if err != nil {
		log.Printf("warning: cache get %s failed: %v", key, err)
		return false
	}
	if !found {
		log.Printf("cache MISS %s", key)
		return false
	}
	if err := json.Unmarshal([]byte(value), dest); err != nil {
		log.Printf("warning: cache value for %s is invalid: %v", key, err)
		return false
	}
	log.Printf("cache HIT %s", key)
	return true
}

// store saves v as JSON. A failure is only logged.
func (r *cachedTaskRepository) store(ctx context.Context, key string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("warning: cache encode %s failed: %v", key, err)
		return
	}
	if err := r.cache.Set(ctx, key, string(data), taskCacheTTL); err != nil {
		log.Printf("warning: cache set %s failed: %v", key, err)
	}
}
