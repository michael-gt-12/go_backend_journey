package Repositories_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"task_manager/Domain"
	"task_manager/Mocks"
	"task_manager/Repositories"
)

// These tests check the cache-aside decorator in isolation: the cache and the
// real repository are both mocks, so we can count exactly who was called.

var (
	anyCtx   = mock.Anything
	anyValue = mock.AnythingOfType("string")
	ttl      = 60 * time.Second
)

func sampleTask() Domain.Task {
	return Domain.Task{
		ID: "t1", Title: "Write tests", Status: "pending", OwnerID: "u1",
		DueDate: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
	}
}

func TestGetByIDMissThenHit(t *testing.T) {
	cache := new(Mocks.CacheMock)
	repo := new(Mocks.TaskRepositoryMock)
	cached := Repositories.NewCachedTaskRepository(repo, cache)
	task := sampleTask()

	// 1st call: miss -> database -> value is written to the cache.
	var stored string
	cache.On("Get", anyCtx, "task:t1").Return("", false, nil).Once()
	repo.On("GetByID", anyCtx, "t1").Return(task, nil).Once()
	cache.On("Set", anyCtx, "task:t1", anyValue, ttl).
		Run(func(a mock.Arguments) { stored = a.String(2) }).
		Return(nil).Once()

	got, err := cached.GetByID(t.Context(), "t1")
	require.NoError(t, err)
	assert.Equal(t, task, got)
	require.NotEmpty(t, stored)

	// 2nd call: hit -> the database is NOT called again.
	cache.On("Get", anyCtx, "task:t1").Return(stored, true, nil).Once()

	got, err = cached.GetByID(t.Context(), "t1")
	require.NoError(t, err)
	assert.Equal(t, task, got)

	repo.AssertNumberOfCalls(t, "GetByID", 1)
	cache.AssertExpectations(t)
	repo.AssertExpectations(t)
}

func TestListVersionBumpInvalidates(t *testing.T) {
	cache := new(Mocks.CacheMock)
	repo := new(Mocks.TaskRepositoryMock)
	cached := Repositories.NewCachedTaskRepository(repo, cache)
	task := sampleTask()
	filter := Repositories.TaskFilter{OwnerID: "u1"}
	normalized := filter.Normalized() // page 1, limit 10
	keyV0 := "tasks:list:u1:v0:status=:page=1:limit=10"
	keyV1 := "tasks:list:u1:v1:status=:page=1:limit=10"

	// List with no version key yet -> version 0 -> miss -> stored under v0.
	cache.On("Get", anyCtx, "tasks:ver:u1").Return("", false, nil).Once()
	cache.On("Get", anyCtx, keyV0).Return("", false, nil).Once()
	repo.On("List", anyCtx, normalized).Return([]Domain.Task{task}, 1, nil).Once()
	cache.On("Set", anyCtx, keyV0, anyValue, ttl).Return(nil).Once()

	_, total, err := cached.List(t.Context(), filter)
	require.NoError(t, err)
	assert.Equal(t, 1, total)

	// A write bumps the owner's version...
	created := sampleTask()
	created.ID = "t2"
	repo.On("Create", anyCtx, mock.AnythingOfType("Domain.Task")).Return(created, nil).Once()
	cache.On("Incr", anyCtx, "tasks:ver:u1").Return(int64(1), nil).Once()

	_, err = cached.Create(t.Context(), Domain.Task{Title: "new", OwnerID: "u1"})
	require.NoError(t, err)

	// ...so the next List builds a v1 key, misses, and goes to the database.
	// The old v0 entry is never read again; its TTL cleans it up.
	cache.On("Get", anyCtx, "tasks:ver:u1").Return("1", true, nil).Once()
	cache.On("Get", anyCtx, keyV1).Return("", false, nil).Once()
	repo.On("List", anyCtx, normalized).Return([]Domain.Task{task, created}, 2, nil).Once()
	cache.On("Set", anyCtx, keyV1, anyValue, ttl).Return(nil).Once()

	_, total, err = cached.List(t.Context(), filter)
	require.NoError(t, err)
	assert.Equal(t, 2, total)

	repo.AssertNumberOfCalls(t, "List", 2)
	cache.AssertExpectations(t)
	repo.AssertExpectations(t)
}

func TestCacheErrorsFallBackToTheDatabase(t *testing.T) {
	redisDown := errors.New("dial tcp: connection refused")
	task := sampleTask()

	t.Run("GetByID: read and write errors are ignored", func(t *testing.T) {
		cache := new(Mocks.CacheMock)
		repo := new(Mocks.TaskRepositoryMock)
		cached := Repositories.NewCachedTaskRepository(repo, cache)

		cache.On("Get", anyCtx, "task:t1").Return("", false, redisDown).Once()
		repo.On("GetByID", anyCtx, "t1").Return(task, nil).Once()
		cache.On("Set", anyCtx, "task:t1", anyValue, ttl).Return(redisDown).Once()

		got, err := cached.GetByID(t.Context(), "t1")
		require.NoError(t, err)
		assert.Equal(t, task, got)
		cache.AssertExpectations(t)
		repo.AssertExpectations(t)
	})

	t.Run("List: version read error skips the cache entirely", func(t *testing.T) {
		cache := new(Mocks.CacheMock)
		repo := new(Mocks.TaskRepositoryMock)
		cached := Repositories.NewCachedTaskRepository(repo, cache)
		filter := Repositories.TaskFilter{OwnerID: "u1"}

		cache.On("Get", anyCtx, "tasks:ver:u1").Return("", false, redisDown).Once()
		repo.On("List", anyCtx, filter.Normalized()).Return([]Domain.Task{task}, 1, nil).Once()

		tasks, total, err := cached.List(t.Context(), filter)
		require.NoError(t, err)
		assert.Equal(t, 1, total)
		assert.Len(t, tasks, 1)
		cache.AssertNotCalled(t, "Set", anyCtx, anyCtx, anyCtx, anyCtx)
		cache.AssertExpectations(t)
		repo.AssertExpectations(t)
	})

	t.Run("Create: a failed version bump does not fail the write", func(t *testing.T) {
		cache := new(Mocks.CacheMock)
		repo := new(Mocks.TaskRepositoryMock)
		cached := Repositories.NewCachedTaskRepository(repo, cache)

		repo.On("Create", anyCtx, mock.AnythingOfType("Domain.Task")).Return(task, nil).Once()
		cache.On("Incr", anyCtx, "tasks:ver:u1").Return(int64(0), redisDown).Once()

		_, err := cached.Create(t.Context(), task)
		require.NoError(t, err)
		cache.AssertExpectations(t)
		repo.AssertExpectations(t)
	})
}
