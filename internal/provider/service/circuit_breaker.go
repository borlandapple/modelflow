package service

import (
	"log/slog"
	"sync"
	"time"

	"github.com/modelflow/modelflow/internal/provider/types"
)

// CircuitBreaker implements the circuit breaker state machine for a single provider.
// States: CLOSED (normal) → OPEN (fast-fail) → HALF_OPEN (probing) → CLOSED or OPEN.
type CircuitBreaker struct {
	mu sync.RWMutex

	providerID string

	state types.CircuitState

	// Failure tracking
	consecutiveFailures int
	lastFailureAt       time.Time
	lastError           string

	// Configuration
	failureThreshold int           // consecutive failures to trip → OPEN
	resetTimeout     time.Duration // time in OPEN before HALF_OPEN
	probeMaxFailures int           // failures allowed in HALF_OPEN before back to OPEN
	probeSuccesses   int           // successes in HALF_OPEN to go CLOSED

	probeSuccessCount int // successes during current HALF_OPEN window
	probeFailureCount int // failures during current HALF_OPEN window
}

// NewCircuitBreaker creates a new circuit breaker with default thresholds.
func NewCircuitBreaker(providerID string) *CircuitBreaker {
	return &CircuitBreaker{
		providerID:       providerID,
		state:            types.CircuitClosed,
		failureThreshold: 5,
		resetTimeout:     30 * time.Second,
		probeMaxFailures: 1,
		probeSuccesses:   1,
	}
}

// State returns the current circuit state (thread-safe).
func (cb *CircuitBreaker) State() types.CircuitState {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// Snapshot returns a runtime snapshot for monitoring.
func (cb *CircuitBreaker) Snapshot() types.ProviderStatusSnapshot {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return types.ProviderStatusSnapshot{
		ProviderID:          cb.providerID,
		Circuit:             cb.state,
		ConsecutiveFailures: cb.consecutiveFailures,
		LastError:           cb.lastError,
		LastCheckAt:         cb.lastFailureAt,
	}
}

// Allow returns true if a request is allowed through right now.
func (cb *CircuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.halfOpenCheck()

	switch cb.state {
	case types.CircuitClosed:
		return true
	case types.CircuitOpen:
		return false
	case types.CircuitHalfOpen:
		return true // Allow probe request
	default:
		return true
	}
}

// halfOpenCheck transitions OPEN → HALF_OPEN after resetTimeout.
func (cb *CircuitBreaker) halfOpenCheck() {
	if cb.state == types.CircuitOpen && time.Since(cb.lastFailureAt) >= cb.resetTimeout {
		cb.state = types.CircuitHalfOpen
		cb.probeSuccessCount = 0
		cb.probeFailureCount = 0
		slog.Info("circuit breaker HALF_OPEN — allowing probe", "provider_id", cb.providerID)
	}
}

// RecordSuccess records a successful provider call.
func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.halfOpenCheck()

	switch cb.state {
	case types.CircuitClosed:
		cb.consecutiveFailures = 0 // reset failure counter on success
	case types.CircuitHalfOpen:
		cb.probeSuccessCount++
		if cb.probeSuccessCount >= cb.probeSuccesses {
			cb.state = types.CircuitClosed
			cb.consecutiveFailures = 0
			slog.Info("circuit breaker CLOSED — back to normal", "provider_id", cb.providerID)
		}
	}
}

// RecordFailure records a failed provider call with the error message.
func (cb *CircuitBreaker) RecordFailure(errMsg string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.halfOpenCheck()

	cb.lastError = errMsg
	cb.lastFailureAt = time.Now()

	switch cb.state {
	case types.CircuitClosed:
		cb.consecutiveFailures++
		if cb.consecutiveFailures >= cb.failureThreshold {
			cb.state = types.CircuitOpen
			slog.Warn("circuit breaker OPEN — tripped by consecutive failures",
				"provider_id", cb.providerID, "failures", cb.consecutiveFailures, "error", errMsg)
		}
	case types.CircuitHalfOpen:
		cb.probeFailureCount++
		cb.consecutiveFailures++
		if cb.probeFailureCount >= cb.probeMaxFailures {
			cb.state = types.CircuitOpen
			slog.Warn("circuit breaker back to OPEN — probe failed",
				"provider_id", cb.providerID, "error", errMsg)
		}
	}
}

// ForceOpen manually trips the circuit (for admin API use).
func (cb *CircuitBreaker) ForceOpen() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.state = types.CircuitOpen
	cb.lastFailureAt = time.Now()
}

// ForceClosed manually resets the circuit (for admin API use).
func (cb *CircuitBreaker) ForceClosed() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.state = types.CircuitClosed
	cb.consecutiveFailures = 0
	cb.probeSuccessCount = 0
	cb.probeFailureCount = 0
}
