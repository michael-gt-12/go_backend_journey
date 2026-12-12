package workers

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
	usecases "supportdesk_ai/Usecases"
)

type memoryWorkerRepo struct {
	mu      sync.Mutex
	order   []string
	tickets map[string]*domain.Ticket
	results map[string]domain.TriageResult
}

func newMemoryWorkerRepo(tickets ...domain.Ticket) *memoryWorkerRepo {
	m := &memoryWorkerRepo{
		tickets: make(map[string]*domain.Ticket, len(tickets)),
		results: make(map[string]domain.TriageResult),
	}
	for i := range tickets {
		t := tickets[i]
		m.order = append(m.order, t.ID)
		m.tickets[t.ID] = &t
	}
	return m
}

func (r *memoryWorkerRepo) IngestWebhookTicket(_ context.Context, _ domain.WebhookTicketInput) (domain.WebhookIngestResult, error) {
	return domain.WebhookIngestResult{}, nil
}

func (r *memoryWorkerRepo) ClaimNextTicket(_ context.Context) (*domain.Ticket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range r.order {
		t := r.tickets[id]
		if t.Status == domain.StatusReceived {
			now := time.Now()
			t.Status = domain.StatusProcessing
			t.Attempts++
			t.ClaimedAt = &now
			cp := *t
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memoryWorkerRepo) SaveTriageSuccess(_ context.Context, ticketID string, result domain.TriageResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.tickets[ticketID]
	t.Status = domain.StatusTriaged
	r.results[ticketID] = result
	return nil
}

func (r *memoryWorkerRepo) MarkTicketNeedsHuman(_ context.Context, ticketID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tickets[ticketID].Status = domain.StatusNeedsHuman
	return nil
}

func (r *memoryWorkerRepo) RequeueTicketForRetry(_ context.Context, ticketID string, decrementAttempt bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.tickets[ticketID]
	t.Status = domain.StatusReceived
	t.ClaimedAt = nil
	if decrementAttempt && t.Attempts > 0 {
		t.Attempts--
	}
	return nil
}

func (r *memoryWorkerRepo) RecoverStuckTickets(_ context.Context, staleAfter time.Duration) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var count int64
	cutoff := time.Now().Add(-staleAfter)
	for _, id := range r.order {
		t := r.tickets[id]
		if t.Status == domain.StatusProcessing && t.ClaimedAt != nil && t.ClaimedAt.Before(cutoff) {
			t.Status = domain.StatusReceived
			t.ClaimedAt = nil
			count++
		}
	}
	return count, nil
}

func (r *memoryWorkerRepo) snapshot(id string) (domain.Ticket, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tickets[id]
	if !ok {
		return domain.Ticket{}, false
	}
	return *t, true
}

func TestTriageWorkerPool_ProcessesThreeTicketsAndSavesResults(t *testing.T) {
	repo := newMemoryWorkerRepo(
		domain.Ticket{ID: "t1", Subject: "Billing", Body: "Charged twice", CustomerEmail: "a@b.com", Status: domain.StatusReceived},
		domain.Ticket{ID: "t2", Subject: "Billing", Body: "Refund needed", CustomerEmail: "b@b.com", Status: domain.StatusReceived},
		domain.Ticket{ID: "t3", Subject: "Billing", Body: "Invoice wrong", CustomerEmail: "c@b.com", Status: domain.StatusReceived},
	)
	uc := usecases.NewTriageUsecase(infrastructure.NewFakeClient(), 2*time.Second)
	pool := NewTriageWorkerPool(repo, uc, TriageWorkerConfig{
		WorkerCount:      2,
		PollInterval:     10 * time.Millisecond,
		RecoveryInterval: 50 * time.Millisecond,
	})

	pool.Start(context.Background())

	require.Eventually(t, func() bool {
		for _, id := range []string{"t1", "t2", "t3"} {
			tk, _ := repo.snapshot(id)
			if tk.Status != domain.StatusTriaged {
				return false
			}
		}
		return true
	}, 2*time.Second, 10*time.Millisecond)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, pool.StopAndWait(shutdownCtx))

	repo.mu.Lock()
	defer repo.mu.Unlock()
	for _, id := range []string{"t1", "t2", "t3"} {
		res, ok := repo.results[id]
		require.True(t, ok)
		require.NotNil(t, res.PromptVersion)
		require.Equal(t, "v1", *res.PromptVersion)
		require.NotNil(t, res.Model)
		require.Equal(t, "fake-triage-v1", *res.Model)
	}
}

func TestTriageWorkerPool_MalformedOutputMarksNeedsHuman(t *testing.T) {
	repo := newMemoryWorkerRepo(
		domain.Ticket{ID: "t_bad", Subject: "Help", Body: "Broken", CustomerEmail: "a@b.com", Status: domain.StatusReceived},
	)
	uc := usecases.NewTriageUsecase(&infrastructure.FakeClient{CannedContent: "{not-json", Model: "fake"}, 2*time.Second)
	pool := NewTriageWorkerPool(repo, uc, TriageWorkerConfig{
		WorkerCount:  1,
		PollInterval: 10 * time.Millisecond,
	})

	pool.Start(context.Background())
	require.Eventually(t, func() bool {
		tk, _ := repo.snapshot("t_bad")
		return tk.Status == domain.StatusNeedsHuman
	}, 2*time.Second, 10*time.Millisecond)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, pool.StopAndWait(shutdownCtx))
}

type flakyRateLimitClient struct {
	mu    sync.Mutex
	calls int
}

func (c *flakyRateLimitClient) Complete(_ context.Context, _ domain.Request) (domain.Response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	if c.calls == 1 {
		return domain.Response{}, &domain.RateLimitError{RetryAfter: 20 * time.Millisecond, Message: "429"}
	}
	return domain.Response{
		Content: `{"category":"technical","priority":"urgent","summary":"Down","suggested_reply":"Fixing now.","confidence":0.9}`,
		Model:   "gemini-test",
	}, nil
}

func TestTriageWorkerPool_RateLimitRequeuesWithoutBurningAttempt(t *testing.T) {
	repo := newMemoryWorkerRepo(
		domain.Ticket{ID: "t_rl", Subject: "Down", Body: "500 error", CustomerEmail: "a@b.com", Status: domain.StatusReceived},
	)
	uc := usecases.NewTriageUsecase(&flakyRateLimitClient{}, 2*time.Second)
	pool := NewTriageWorkerPool(repo, uc, TriageWorkerConfig{
		WorkerCount:    1,
		PollInterval:   10 * time.Millisecond,
		RateLimitPause: 20 * time.Millisecond,
	})

	pool.Start(context.Background())
	require.Eventually(t, func() bool {
		tk, _ := repo.snapshot("t_rl")
		return tk.Status == domain.StatusTriaged
	}, 2*time.Second, 10*time.Millisecond)

	tk, _ := repo.snapshot("t_rl")
	// First attempt got 429 and was refunded, second attempt succeeded -> Attempts == 1.
	require.Equal(t, 1, tk.Attempts)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, pool.StopAndWait(shutdownCtx))
}

func TestTriageWorkerPool_ProviderErrorExhaustsAttemptsToNeedsHuman(t *testing.T) {
	repo := newMemoryWorkerRepo(
		domain.Ticket{ID: "t_err", Subject: "Error", Body: "Help", CustomerEmail: "a@b.com", Status: domain.StatusReceived},
	)
	uc := usecases.NewTriageUsecase(&infrastructure.FakeClient{Err: errors.New("timeout")}, 2*time.Second)
	pool := NewTriageWorkerPool(repo, uc, TriageWorkerConfig{
		WorkerCount:  1,
		PollInterval: 5 * time.Millisecond,
		MaxAttempts:  3,
		BackoffBase:  5 * time.Millisecond,
	})

	pool.Start(context.Background())
	require.Eventually(t, func() bool {
		tk, _ := repo.snapshot("t_err")
		return tk.Status == domain.StatusNeedsHuman
	}, 2*time.Second, 10*time.Millisecond)

	tk, _ := repo.snapshot("t_err")
	require.Equal(t, 3, tk.Attempts)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, pool.StopAndWait(shutdownCtx))
}

func TestTriageWorkerPool_RecoversStuckTicket(t *testing.T) {
	stale := time.Now().Add(-10 * time.Minute)
	repo := newMemoryWorkerRepo(
		domain.Ticket{
			ID:            "t_stuck",
			Subject:       "Billing",
			Body:          "Stuck ticket",
			CustomerEmail: "a@b.com",
			Status:        domain.StatusProcessing,
			Attempts:      1,
			ClaimedAt:     &stale,
		},
	)
	uc := usecases.NewTriageUsecase(infrastructure.NewFakeClient(), 2*time.Second)
	pool := NewTriageWorkerPool(repo, uc, TriageWorkerConfig{
		WorkerCount:      1,
		PollInterval:     10 * time.Millisecond,
		RecoveryInterval: 20 * time.Millisecond,
		StuckAfter:       5 * time.Minute,
	})

	pool.Start(context.Background())
	require.Eventually(t, func() bool {
		tk, _ := repo.snapshot("t_stuck")
		return tk.Status == domain.StatusTriaged
	}, 2*time.Second, 10*time.Millisecond)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, pool.StopAndWait(shutdownCtx))
	_ = fmt.Sprintf("done")
}
