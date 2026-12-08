package Repositories

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"task_manager/Domain"
)

// memCache is an in-memory cache for tests (it ignores TTLs).
type memCache map[string]string

func (m memCache) Get(_ context.Context, k string) (string, bool, error) {
	v, ok := m[k]
	return v, ok, nil
}

func (m memCache) Set(_ context.Context, k, v string, _ time.Duration) error {
	m[k] = v
	return nil
}

func (m memCache) Delete(_ context.Context, keys ...string) error {
	for _, k := range keys {
		delete(m, k)
	}
	return nil
}

func (m memCache) Incr(_ context.Context, k string) (int64, error) {
	n, _ := strconv.ParseInt(m[k], 10, 64)
	n++
	m[k] = strconv.FormatInt(n, 10)
	return n, nil
}

// stubRepo implements only the methods these tests call.
type stubRepo struct {
	TaskRepository
	tasks []Domain.Task
}

func (s *stubRepo) List(_ context.Context, f TaskFilter) ([]Domain.Task, int, error) {
	var out []Domain.Task
	for _, t := range s.tasks {
		if t.OwnerID == f.OwnerID {
			out = append(out, t)
		}
	}
	return out, len(out), nil
}

func (s *stubRepo) Create(_ context.Context, t Domain.Task) (Domain.Task, error) {
	s.tasks = append(s.tasks, t)
	return t, nil
}

func (s *stubRepo) Reassign(_ context.Context, from, to string) (int, error) {
	moved := 0
	for i := range s.tasks {
		if s.tasks[i].OwnerID == from {
			s.tasks[i].OwnerID = to
			moved++
		}
	}
	return moved, nil
}

func TestCreateInvalidatesCachedList(t *testing.T) {
	ctx := context.Background()
	repo := NewCachedTaskRepository(&stubRepo{}, memCache{})
	f := TaskFilter{OwnerID: "u1"}

	_, total, err := repo.List(ctx, f) // caches the empty list
	require.NoError(t, err)
	assert.Equal(t, 0, total)

	_, err = repo.Create(ctx, Domain.Task{ID: "t1", OwnerID: "u1"})
	require.NoError(t, err)

	_, total, err = repo.List(ctx, f)
	require.NoError(t, err)
	assert.Equal(t, 1, total)
}

func TestReassignInvalidatesBothUsers(t *testing.T) {
	ctx := context.Background()
	stub := &stubRepo{tasks: []Domain.Task{{ID: "t1", OwnerID: "u1"}}}
	c := memCache{"task:t1": "old"}

	moved, err := NewCachedTaskReassigner(stub, stub, c).Reassign(ctx, "u1", "u2")
	require.NoError(t, err)

	assert.Equal(t, 1, moved)
	assert.NotContains(t, c, "task:t1")
	assert.Equal(t, "1", c["tasks:ver:u1"])
	assert.Equal(t, "1", c["tasks:ver:u2"])
}
