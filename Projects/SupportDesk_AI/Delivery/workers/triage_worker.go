package workers

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	domain "supportdesk_ai/Domain"
	usecases "supportdesk_ai/Usecases"
)

// TriageWorkerConfig configures the background triage worker pool.
type TriageWorkerConfig struct {
	WorkerCount      int
	PollInterval     time.Duration
	RecoveryInterval time.Duration
	StuckAfter       time.Duration
	MaxAttempts      int
	BackoffBase      time.Duration
	RateLimitPause   time.Duration
	DBTimeout        time.Duration
	JobTimeout       time.Duration
}

// TriageWorkerPool runs N concurrent workers that claim and triage support tickets.
type TriageWorkerPool struct {
	repo    domain.TicketRepository
	triage  usecases.TriageUsecase
	cfg     TriageWorkerConfig
	pauseMu sync.Mutex
	pauseTo time.Time

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewTriageWorkerPool creates a TriageWorkerPool with sensible defaults for unset fields.
func NewTriageWorkerPool(repo domain.TicketRepository, triage usecases.TriageUsecase, cfg TriageWorkerConfig) *TriageWorkerPool {
	if cfg.WorkerCount <= 0 {
		cfg.WorkerCount = 2
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 2 * time.Second
	}
	if cfg.RecoveryInterval <= 0 {
		cfg.RecoveryInterval = 1 * time.Minute
	}
	if cfg.StuckAfter <= 0 {
		cfg.StuckAfter = 5 * time.Minute
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 3
	}
	if cfg.BackoffBase <= 0 {
		cfg.BackoffBase = 2 * time.Second
	}
	if cfg.RateLimitPause <= 0 {
		cfg.RateLimitPause = 15 * time.Second
	}
	if cfg.DBTimeout <= 0 {
		cfg.DBTimeout = 5 * time.Second
	}
	if cfg.JobTimeout <= 0 {
		cfg.JobTimeout = 90 * time.Second
	}

	return &TriageWorkerPool{
		repo:   repo,
		triage: triage,
		cfg:    cfg,
	}
}

// Start launches the worker goroutines and the stuck-ticket recovery loop.
func (p *TriageWorkerPool) Start(parentCtx context.Context) {
	ctx, cancel := context.WithCancel(parentCtx)
	p.cancel = cancel

	// Recover any tickets left stuck in processing from a previous crash.
	p.recoverOnce(ctx)

	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		p.runRecoveryLoop(ctx)
	}()

	for i := 0; i < p.cfg.WorkerCount; i++ {
		workerID := i + 1
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			p.runWorker(ctx, workerID)
		}()
	}
}

// StopAndWait stops claiming new tickets and waits for in-progress jobs to finish.
func (p *TriageWorkerPool) StopAndWait(shutdownCtx context.Context) error {
	if p.cancel != nil {
		p.cancel()
	}

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-shutdownCtx.Done():
		return shutdownCtx.Err()
	}
}

func (p *TriageWorkerPool) runRecoveryLoop(ctx context.Context) {
	ticker := time.NewTicker(p.cfg.RecoveryInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.recoverOnce(ctx)
		}
	}
}

func (p *TriageWorkerPool) recoverOnce(ctx context.Context) {
	dbCtx, cancel := context.WithTimeout(ctx, p.cfg.DBTimeout)
	defer cancel()

	recovered, err := p.repo.RecoverStuckTickets(dbCtx, p.cfg.StuckAfter)
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("stuck-ticket recovery error: %v", err)
		return
	}
	if recovered > 0 {
		log.Printf("recovered %d stuck processing ticket(s)", recovered)
	}
}

func (p *TriageWorkerPool) runWorker(ctx context.Context, workerID int) {
	for {
		if ctx.Err() != nil {
			return
		}
		if !p.waitIfPaused(ctx) {
			return
		}

		claimCtx, cancelClaim := context.WithTimeout(ctx, p.cfg.DBTimeout)
		ticket, err := p.repo.ClaimNextTicket(claimCtx)
		cancelClaim()

		if err != nil {
			if !errors.Is(err, context.Canceled) {
				log.Printf("worker %d claim error: %v", workerID, err)
			}
			if !sleepWithContext(ctx, p.cfg.PollInterval) {
				return
			}
			continue
		}

		if ticket == nil {
			if !sleepWithContext(ctx, p.cfg.PollInterval) {
				return
			}
			continue
		}

		p.processTicket(ctx, workerID, *ticket)
	}
}

func (p *TriageWorkerPool) processTicket(shutdownCtx context.Context, workerID int, ticket domain.Ticket) {
	// Detach from shutdownCtx so an already-claimed ticket can finish gracefully (NFR-5).
	jobCtx, cancelJob := context.WithTimeout(context.Background(), p.cfg.JobTimeout)
	defer cancelJob()

	outcome, err := p.triage.TriageTicket(jobCtx, ticket)
	if err == nil {
		dbCtx, cancelDB := context.WithTimeout(context.Background(), p.cfg.DBTimeout)
		defer cancelDB()

		cat := outcome.Output.Category
		prio := outcome.Output.Priority
		summary := outcome.Output.Summary
		reply := outcome.Output.SuggestedReply
		conf := outcome.Output.Confidence
		version := outcome.PromptVersion
		model := outcome.Model
		latency := outcome.LatencyMS

		saveErr := p.repo.SaveTriageSuccess(dbCtx, ticket.ID, domain.TriageResult{
			TicketID:       ticket.ID,
			Category:       &cat,
			Priority:       &prio,
			Summary:        &summary,
			SuggestedReply: &reply,
			Confidence:     &conf,
			PromptVersion:  &version,
			Model:          &model,
			LatencyMS:      &latency,
		})
		if saveErr != nil {
			log.Printf("worker %d save triage error for ticket %s: %v", workerID, ticket.ID, saveErr)
		}
		return
	}

	// FR-16: invalid/malformed JSON after retry -> needs_human immediately.
	if errors.Is(err, domain.ErrInvalidTriageOutput) {
		log.Printf("worker %d marking ticket %s needs_human due to invalid output: %v", workerID, ticket.ID, err)
		p.markNeedsHuman(workerID, ticket.ID)
		return
	}

	// FR-39: 429 quota exceeded -> requeue without burning an attempt and pause workers.
	if errors.Is(err, domain.ErrRateLimited) {
		pause := p.cfg.RateLimitPause
		var rlErr *domain.RateLimitError
		if errors.As(err, &rlErr) && rlErr.RetryAfter > 0 {
			pause = rlErr.RetryAfter
		}
		p.setPause(pause)

		dbCtx, cancelDB := context.WithTimeout(context.Background(), p.cfg.DBTimeout)
		defer cancelDB()
		if reqErr := p.repo.RequeueTicketForRetry(dbCtx, ticket.ID, true); reqErr != nil {
			log.Printf("worker %d requeue after 429 error for ticket %s: %v", workerID, ticket.ID, reqErr)
		}
		return
	}

	// FR-17: provider error or timeout -> exponential backoff up to MaxAttempts, then needs_human.
	if ticket.Attempts >= p.cfg.MaxAttempts {
		log.Printf("worker %d marking ticket %s needs_human after %d attempts: %v", workerID, ticket.ID, ticket.Attempts, err)
		p.markNeedsHuman(workerID, ticket.ID)
		return
	}

	backoff := p.cfg.BackoffBase * (1 << (ticket.Attempts - 1))
	if !sleepWithContext(shutdownCtx, backoff) {
		// Shutting down: requeue without losing the ticket.
		dbCtx, cancelDB := context.WithTimeout(context.Background(), p.cfg.DBTimeout)
		defer cancelDB()
		_ = p.repo.RequeueTicketForRetry(dbCtx, ticket.ID, false)
		return
	}

	dbCtx, cancelDB := context.WithTimeout(context.Background(), p.cfg.DBTimeout)
	defer cancelDB()
	if reqErr := p.repo.RequeueTicketForRetry(dbCtx, ticket.ID, false); reqErr != nil {
		log.Printf("worker %d requeue error for ticket %s: %v", workerID, ticket.ID, reqErr)
	}
}

func (p *TriageWorkerPool) markNeedsHuman(workerID int, ticketID string) {
	dbCtx, cancel := context.WithTimeout(context.Background(), p.cfg.DBTimeout)
	defer cancel()
	if err := p.repo.MarkTicketNeedsHuman(dbCtx, ticketID); err != nil {
		log.Printf("worker %d mark needs_human error for ticket %s: %v", workerID, ticketID, err)
	}
}

func (p *TriageWorkerPool) setPause(d time.Duration) {
	p.pauseMu.Lock()
	defer p.pauseMu.Unlock()
	until := time.Now().Add(d)
	if until.After(p.pauseTo) {
		p.pauseTo = until
	}
}

func (p *TriageWorkerPool) waitIfPaused(ctx context.Context) bool {
	p.pauseMu.Lock()
	remaining := time.Until(p.pauseTo)
	p.pauseMu.Unlock()

	if remaining <= 0 {
		return true
	}
	return sleepWithContext(ctx, remaining)
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
