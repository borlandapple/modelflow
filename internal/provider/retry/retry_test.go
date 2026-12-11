package retry

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

func TestParseRetryAfter(t *testing.T) {
	h := http.Header{}
	h.Set("Retry-After", "3")
	if got := ParseRetryAfter(h); got != 3*time.Second {
		t.Fatalf("delta-seconds = %v, want 3s", got)
	}
	h.Set("Retry-After", time.Now().Add(2*time.Second).UTC().Format(http.TimeFormat))
	got := ParseRetryAfter(h)
	if got < time.Second || got > 3*time.Second {
		t.Fatalf("HTTP-date = %v, want ~2s", got)
	}
	h.Set("Retry-After", "nonsense")
	if got := ParseRetryAfter(h); got != 0 {
		t.Fatalf("invalid header = %v, want 0", got)
	}
}

func TestIsRetryable(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{apperrors.New(apperrors.ErrProviderRateLimited, "429", nil), true},
		{apperrors.New(apperrors.ErrProviderTimeout, "timeout", nil), true},
		{apperrors.New(apperrors.ErrProviderUnavailable, "5xx", nil), true},
		{apperrors.New(apperrors.ErrAuthFailed, "401", nil), false},
		{apperrors.New(apperrors.ErrModelNotFound, "404", nil), false},
		{apperrors.New(apperrors.ErrBudgetExceeded, "402", nil), false},
		{context.Canceled, false},
	}
	for _, tc := range cases {
		if got := IsRetryable(tc.err); got != tc.want {
			t.Errorf("IsRetryable(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func TestDoRetriesThenSucceeds(t *testing.T) {
	policy := Policy{MaxAttempts: 3, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond}
	calls := 0
	err := Do(context.Background(), policy, func() error {
		calls++
		if calls < 3 {
			return apperrors.New(apperrors.ErrProviderRateLimited, "429", nil)
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("calls=%d err=%v, want 3 calls and success", calls, err)
	}
}

func TestDoStopsOnNonRetryable(t *testing.T) {
	policy := Policy{MaxAttempts: 3, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond}
	calls := 0
	err := Do(context.Background(), policy, func() error {
		calls++
		return apperrors.New(apperrors.ErrAuthFailed, "401", nil)
	})
	if !errors.As(err, new(*apperrors.AppError)) || calls != 1 {
		t.Fatalf("calls=%d err=%v, want 1 call and auth error", calls, err)
	}
}

func TestDoHonoursRetryAfterAndDeadline(t *testing.T) {
	policy := Policy{MaxAttempts: 3, BaseDelay: time.Millisecond, MaxDelay: 50 * time.Millisecond}
	base := apperrors.New(apperrors.ErrProviderRateLimited, "429", nil)
	rateErr := &RetryAfterError{Cause: base, Delay: 30 * time.Millisecond}
	if got := Backoff(policy, 0, rateErr); got != 30*time.Millisecond {
		t.Fatalf("Retry-After backoff = %v, want 30ms", got)
	}
	// Full jitter must be within [0, maxDelay].
	for i := 0; i < 100; i++ {
		got := Backoff(policy, i, apperrors.New(apperrors.ErrProviderTimeout, "timeout", nil))
		if got < 0 || got > policy.MaxDelay {
			t.Fatalf("jitter out of range: %v", got)
		}
	}
}

func TestDoStopsWhenContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	policy := Policy{MaxAttempts: 5, BaseDelay: time.Hour, MaxDelay: time.Hour}
	calls := 0
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()
	err := Do(ctx, policy, func() error {
		calls++
		return apperrors.New(apperrors.ErrProviderRateLimited, "429", nil)
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if calls >= 2 {
		t.Fatalf("calls = %d, want cancellation during first backoff", calls)
	}
}

func TestSetDefaultPolicy(t *testing.T) {
	old := DefaultPolicy()
	t.Cleanup(func() { SetDefaultPolicy(old) })
	SetDefaultPolicy(Policy{MaxAttempts: 7})
	if DefaultPolicy().MaxAttempts != 7 {
		t.Fatal("default policy not applied")
	}
}
