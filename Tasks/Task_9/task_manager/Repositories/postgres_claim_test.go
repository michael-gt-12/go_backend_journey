package Repositories

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func claimTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	_, err = pool.Exec(context.Background(), `TRUNCATE tasks, users CASCADE`)
	require.NoError(t, err)
	return pool
}

func claimSeedTasks(t *testing.T, pool *pgxpool.Pool, n int, due time.Time, status string) {
	t.Helper()
	ctx := context.Background()
	var uid string
	err := pool.QueryRow(ctx,
		`INSERT INTO users (username, password_hash, role)
		 VALUES ('claim_user_'||gen_random_uuid()::text, 'x', 'user') RETURNING id::text`).Scan(&uid)
	require.NoError(t, err)
	_, err = pool.Exec(ctx,
		`INSERT INTO tasks (user_id, title, due_date, status)
		 SELECT $1::uuid, 'task '||g, $2, $3 FROM generate_series(1, $4::int) g`,
		uid, due.UTC(), status, n)
	require.NoError(t, err)
}

func TestClaimDueTasks_ConcurrentClaimersNeverOverlap(t *testing.T) {
	pool := claimTestPool(t)
	repo := NewPostgresTaskRepository(pool)
	claimSeedTasks(t, pool, 30, time.Now().Add(-time.Minute), "pending")

	const claimers = 5
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	seen := map[string]int{}

	for i := 0; i < claimers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for {
				got, err := repo.ClaimDueTasks(context.Background(), time.Now(), 4)
				if err != nil {
					t.Errorf("claim failed: %v", err)
					return
				}
				if len(got) == 0 {
					return
				}
				mu.Lock()
				for _, task := range got {
					seen[task.ID]++
				}
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()

	require.Len(t, seen, 30, "every due task must be claimed")
	for id, n := range seen {
		require.Equal(t, 1, n, "task %s was claimed %d times", id, n)
	}
}

func TestClaimDueTasks_SkipsDoneFutureAndAlreadyQueued(t *testing.T) {
	pool := claimTestPool(t)
	repo := NewPostgresTaskRepository(pool)
	claimSeedTasks(t, pool, 3, time.Now().Add(-time.Minute), "done")  // done: skipped
	claimSeedTasks(t, pool, 3, time.Now().Add(time.Hour), "pending")  // future: skipped
	claimSeedTasks(t, pool, 2, time.Now().Add(-time.Hour), "pending") // overdue: claimed

	got, err := repo.ClaimDueTasks(context.Background(), time.Now(), 10)
	require.NoError(t, err)
	require.Len(t, got, 2)

	again, err := repo.ClaimDueTasks(context.Background(), time.Now(), 10)
	require.NoError(t, err)
	require.Empty(t, again, "already queued tasks must not be claimed twice")
}
