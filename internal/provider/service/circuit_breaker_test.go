package service

import (
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestCircuitBreaker_InitialState(t *testing.T) {
	cb := NewCircuitBreaker("test-provider")

	if cb.State() != types.CircuitClosed {
		t.Errorf("initial state should be CLOSED, got %s", cb.State())
	}
	if !cb.Allow() {
		t.Error("newly created circuit should allow requests")
	}
}

func TestCircuitBreaker_TripsOnConsecutiveFailures(t *testing.T) {
	cb := NewCircuitBreaker("test-provider")

	// Default threshold is 5 — 4 failures still CLOSED
	for i := 0; i < 4; i++ {
		cb.RecordFailure("error")
	}
	if cb.State() != types.CircuitClosed {
		t.Errorf("4 failures — should still be CLOSED, got %s", cb.State())
	}
	if !cb.Allow() {
		t.Error("should still allow before threshold")
	}

	// 5th failure → trip
	cb.RecordFailure("error")
	if cb.State() != types.CircuitOpen {
		t.Errorf("5 consecutive failures should trip to OPEN, got %s", cb.State())
	}
	if cb.Allow() {
		t.Error("OPEN circuit should NOT allow requests")
	}

	// Subsequent failures don't change state
	cb.RecordFailure("more errors")
	if cb.State() != types.CircuitOpen {
		t.Errorf("should stay OPEN, got %s", cb.State())
	}
}

func TestCircuitBreaker_SuccessResetsCounter(t *testing.T) {
	cb := NewCircuitBreaker("test-provider")

	// 3 failures
	for i := 0; i < 3; i++ {
		cb.RecordFailure("err")
	}

	// 1 success → reset counter
	cb.RecordSuccess()

	// Now 4 more failures needed to trip, not 2
	for i := 0; i < 4; i++ {
		cb.RecordFailure("err")
	}
	if cb.State() != types.CircuitClosed {
		t.Errorf("counter should have reset — should be CLOSED, got %s", cb.State())
	}

	cb.RecordFailure("err") // 5th after reset
	if cb.State() != types.CircuitOpen {
		t.Errorf("should be OPEN, got %s", cb.State())
	}
}

func TestCircuitBreaker_HalfOpenTransition(t *testing.T) {
	cb := NewCircuitBreaker("test-provider")
	cb.resetTimeout = 10 * time.Millisecond // very short for test

	// Trip it
	for i := 0; i < 5; i++ {
		cb.RecordFailure("err")
	}
	if cb.State() != types.CircuitOpen {
		t.Fatalf("should be OPEN, got %s", cb.State())
	}

	// Wait for reset
	time.Sleep(20 * time.Millisecond)

	// Now Allow() should trigger HALF_OPEN transition
	if !cb.Allow() {
		t.Error("HALF_OPEN should allow probe request")
	}
	if cb.State() != types.CircuitHalfOpen {
		t.Errorf("should be HALF_OPEN after timeout, got %s", cb.State())
	}
}

func TestCircuitBreaker_HalfOpen_SuccessCloses(t *testing.T) {
	cb := NewCircuitBreaker("test-provider")
	cb.resetTimeout = 10 * time.Millisecond

	// Trip
	for i := 0; i < 5; i++ {
		cb.RecordFailure("err")
	}
	time.Sleep(20 * time.Millisecond)

	// Allow transitions to HALF_OPEN
	cb.Allow()
	if cb.State() != types.CircuitHalfOpen {
		t.Fatalf("precondition: HALF_OPEN expected, got %s", cb.State())
	}

	// 1 success → CLOSED
	cb.RecordSuccess()
	if cb.State() != types.CircuitClosed {
		t.Errorf("probe success should close circuit, got %s", cb.State())
	}
}

func TestCircuitBreaker_HalfOpen_FailureOpens(t *testing.T) {
	cb := NewCircuitBreaker("test-provider")
	cb.resetTimeout = 10 * time.Millisecond

	for i := 0; i < 5; i++ {
		cb.RecordFailure("err")
	}
	time.Sleep(20 * time.Millisecond)

	cb.Allow() // → HALF_OPEN
	if cb.State() != types.CircuitHalfOpen {
		t.Fatalf("precondition: HALF_OPEN expected, got %s", cb.State())
	}

	// Failure during HALF_OPEN → back to OPEN
	cb.RecordFailure("probe failed")
	if cb.State() != types.CircuitOpen {
		t.Errorf("probe failure should reopen circuit, got %s", cb.State())
	}
}

func TestCircuitBreaker_ForceStates(t *testing.T) {
	cb := NewCircuitBreaker("test-provider")

	cb.ForceOpen()
	if cb.State() != types.CircuitOpen {
		t.Errorf("ForceOpen failed, state=%s", cb.State())
	}
	if cb.Allow() {
		t.Error("should block after ForceOpen")
	}

	cb.ForceClosed()
	if cb.State() != types.CircuitClosed {
		t.Errorf("ForceClosed failed, state=%s", cb.State())
	}
	if !cb.Allow() {
		t.Error("should allow after ForceClosed")
	}
}

func TestCircuitBreaker_Snapshot(t *testing.T) {
	cb := NewCircuitBreaker("my-provider")

	for i := 0; i < 3; i++ {
		cb.RecordFailure("err-3")
	}

	snap := cb.Snapshot()
	if snap.ProviderID != "my-provider" {
		t.Errorf("provider_id mismatch: %s", snap.ProviderID)
	}
	if snap.Circuit != types.CircuitClosed {
		t.Errorf("should still be CLOSED, got %s", snap.Circuit)
	}
	if snap.ConsecutiveFailures != 3 {
		t.Errorf("failures should be 3, got %d", snap.ConsecutiveFailures)
	}
	if snap.LastError == "" {
		t.Error("LastError should be set")
	}
}

func TestCircuitBreaker_StateString(t *testing.T) {
	if types.CircuitClosed.String() != "CLOSED" {
		t.Errorf("CLOSED.String() = %s", types.CircuitClosed.String())
	}
	if types.CircuitOpen.String() != "OPEN" {
		t.Errorf("OPEN.String() = %s", types.CircuitOpen.String())
	}
	if types.CircuitHalfOpen.String() != "HALF_OPEN" {
		t.Errorf("HALF_OPEN.String() = %s", types.CircuitHalfOpen.String())
	}
}
