// Package retry provides the single outbound retry executor for Provider calls.
// It uses exponential backoff with full jitter, honours Retry-After, and respects
// the caller's context deadline. It deliberately does NOT reuse AppError.Retryable
// because ErrProviderUnavailable is marked retryable by default while the
// architecture design assigns that case to AUTO failover instead.
package retry

import (
	"context"
	"errors"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// Policy controls outbound retries. MaxAttempts is the number of EXTRA attempts.
type Policy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

var (
	defaultMu     sync.RWMutex
	defaultPolicy = Policy{} // disabled until configured by cmd/api
)

// SetDefaultPolicy configures the process-wide outbound retry policy.
// Called once at startup from MOMELFLOW_PROVIDER_RETRY_* config.
func SetDefaultPolicy(p Policy) {
	defaultMu.Lock()
	defaultPolicy = p
	defaultMu.Unlock()
}

// DefaultPolicy returns the current process-wide policy.
func DefaultPolicy() Policy {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultPolicy
}

// RetryAfterError carries the upstream Retry-After delay while preserving the
// underlying AppError so errors.As still works for classification.
type RetryAfterError struct {
	Cause error
	Delay time.Duration
}

func (e *RetryAfterError) Error() string { return e.Cause.Error() }
func (e *RetryAfterError) Unwrap() error { return e.Cause }

// ParseRetryAfter accepts both delta-seconds and HTTP-date forms.
// A non-positive result means "no usable hint".
func ParseRetryAfter(h http.Header) time.Duration {
	if h == nil {
		return 0
	}
	raw := h.Get("Retry-After")
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(raw); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// IsRetryable classifies Provider errors. Authentication, model-not-found,
// parameter and budget errors are never retried here — they belong to failover
// or immediate rejection.
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) {
		return false
	}
	switch appErr.Code {
	case apperrors.ErrProviderRateLimited,
		apperrors.ErrProviderTimeout,
		apperrors.ErrProviderUnavailable:
		return true
	default:
		return false
	}
}

// Backoff returns the delay before the given retry (0-based). Full jitter is
// applied so concurrent clients do not retry in lockstep.
func Backoff(policy Policy, retryIndex int, err error) time.Duration {
	maxDelay := policy.MaxDelay
	if maxDelay <= 0 {
		maxDelay = 5 * time.Second
	}
	base := policy.BaseDelay
	if base <= 0 {
		base = 200 * time.Millisecond
	}

	var ra *RetryAfterError
	if errors.As(err, &ra) && ra.Delay > 0 {
		if ra.Delay > maxDelay {
			return maxDelay
		}
		return ra.Delay
	}

	cap := base
	for i := 0; i < retryIndex && cap < maxDelay; i++ {
		if cap > maxDelay/2 {
			cap = maxDelay
			break
		}
		cap *= 2
	}
	if cap > maxDelay {
		cap = maxDelay
	}
	if cap <= 0 {
		return 0
	}
	return time.Duration(rand.Int63n(int64(cap) + 1))
}

// Do executes op with the configured retry policy. Waiting is interruptible by ctx.
func Do(ctx context.Context, policy Policy, op func() error) error {
	if policy.MaxAttempts <= 0 {
		return op()
	}
	var err error
	for attempt := 0; ; attempt++ {
		if attempt > 0 {
			delay := Backoff(policy, attempt-1, err)
			if delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return ctx.Err()
				case <-timer.C:
				}
			}
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		err = op()
		if err == nil {
			return nil
		}
		if attempt >= policy.MaxAttempts || !IsRetryable(err) || ctx.Err() != nil {
			return err
		}
	}
}
