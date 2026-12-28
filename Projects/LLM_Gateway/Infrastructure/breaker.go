package infrastructure

import (
	"log/slog"
	"sync"
	"time"
)

type breakerState int

const (
	stateClosed breakerState = iota
	stateOpen
	stateHalfOpen
)

func (s breakerState) String() string {
	switch s {
	case stateClosed:
		return "closed"
	case stateOpen:
		return "open"
	case stateHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

type targetBreaker struct {
	state            breakerState
	failures         int
	openedAt         time.Time
	halfOpenInFlight bool
}

// BreakerRegistry manages one circuit breaker per target (provider:model).
type BreakerRegistry struct {
	mu               sync.Mutex
	breakers         map[string]*targetBreaker
	failureThreshold int
	cooldown         time.Duration
	logger           *slog.Logger
	now              func() time.Time
	onStateChange    func(target string, state int)
}

// NewBreakerRegistry constructs a BreakerRegistry.
func NewBreakerRegistry(failureThreshold int, cooldown time.Duration, logger *slog.Logger) *BreakerRegistry {
	if failureThreshold <= 0 {
		failureThreshold = 5
	}
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &BreakerRegistry{
		breakers:         make(map[string]*targetBreaker),
		failureThreshold: failureThreshold,
		cooldown:         cooldown,
		logger:           logger,
		now:              time.Now,
	}
}

// SetStateObserver registers a callback invoked whenever a target's breaker state changes.
func (r *BreakerRegistry) SetStateObserver(fn func(target string, state int)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onStateChange = fn
}

// Allow reports whether a request may attempt target right now.
func (r *BreakerRegistry) Allow(target string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	b := r.getOrCreate(target)
	switch b.state {
	case stateClosed:
		return true
	case stateOpen:
		if r.now().Sub(b.openedAt) >= r.cooldown {
			r.transitionLocked(target, b, stateHalfOpen)
			b.halfOpenInFlight = true
			return true
		}
		return false
	case stateHalfOpen:
		if b.halfOpenInFlight {
			return false
		}
		b.halfOpenInFlight = true
		return true
	default:
		return true
	}
}

// RecordSuccess resets failures and closes the breaker if it was half-open.
func (r *BreakerRegistry) RecordSuccess(target string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	b := r.getOrCreate(target)
	b.failures = 0
	b.halfOpenInFlight = false
	if b.state != stateClosed {
		r.transitionLocked(target, b, stateClosed)
	}
}

// RecordFailure increments consecutive failures and opens the breaker when threshold is reached.
func (r *BreakerRegistry) RecordFailure(target string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	b := r.getOrCreate(target)
	b.halfOpenInFlight = false

	if b.state == stateHalfOpen {
		b.openedAt = r.now()
		r.transitionLocked(target, b, stateOpen)
		return
	}

	b.failures++
	if b.state == stateClosed && b.failures >= r.failureThreshold {
		b.openedAt = r.now()
		r.transitionLocked(target, b, stateOpen)
	}
}

// State returns the current state string for target (useful for tests/metrics).
func (r *BreakerRegistry) State(target string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.breakers[target]
	if !ok {
		return stateClosed.String()
	}
	return b.state.String()
}

func (r *BreakerRegistry) getOrCreate(target string) *targetBreaker {
	b, ok := r.breakers[target]
	if !ok {
		b = &targetBreaker{state: stateClosed}
		r.breakers[target] = b
	}
	return b
}

func (r *BreakerRegistry) transitionLocked(target string, b *targetBreaker, next breakerState) {
	prev := b.state
	b.state = next
	if r.onStateChange != nil {
		r.onStateChange(target, int(next))
	}
	r.logger.Warn("circuit breaker state changed",
		"target", target,
		"from", prev.String(),
		"to", next.String(),
		"failures", b.failures,
	)
}
