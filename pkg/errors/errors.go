// Package errors provides unified error types for ModelFlow AI.
// See docs/01-architecture/06-异常处理与降级机制设计.md
package errors

import (
	"errors"
	"fmt"
)

// ErrorCode represents a stable, machine-readable error code.
type ErrorCode string

const (
	// Generic
	ErrInvalidParam ErrorCode = "INVALID_PARAM"
	ErrUnauthorized ErrorCode = "UNAUTHORIZED"
	ErrForbidden    ErrorCode = "FORBIDDEN"
	ErrNotFound     ErrorCode = "NOT_FOUND"
	ErrInternal     ErrorCode = "INTERNAL_ERROR"
	// ErrRequestBodyTooLarge maps to HTTP 413 (M-5 request body cap).
	// Wire code REQUEST_TOO_LARGE matches docs/03-api/01 error-code table.
	ErrRequestBodyTooLarge ErrorCode = "REQUEST_TOO_LARGE"

	// Provider errors
	ErrProviderUnavailable ErrorCode = "PROVIDER_UNAVAILABLE"
	ErrProviderTimeout     ErrorCode = "PROVIDER_TIMEOUT"
	ErrProviderRateLimited ErrorCode = "PROVIDER_RATE_LIMITED"
	ErrAuthFailed          ErrorCode = "PROVIDER_AUTH_FAILED"
	ErrModelNotFound       ErrorCode = "MODEL_NOT_FOUND"

	// Router errors
	ErrNoCandidateModel ErrorCode = "NO_CANDIDATE_MODEL"
	ErrRoutingDisabled  ErrorCode = "ROUTING_DISABLED"

	// Prompt errors
	ErrPromptOptimization ErrorCode = "PROMPT_OPTIMIZATION_FAILED"

	// Quality errors
	ErrQualityFailed ErrorCode = "QUALITY_VALIDATION_FAILED"

	// Budget errors
	ErrBudgetExceeded ErrorCode = "BUDGET_EXCEEDED"
	ErrBudgetConflict ErrorCode = "BUDGET_CONFLICT"

	// Security errors
	ErrPromptInjection ErrorCode = "PROMPT_INJECTION_DETECTED"
	// ErrLoginThrottled maps to HTTP 429 (L-5 per-account login backoff).
	ErrLoginThrottled ErrorCode = "LOGIN_THROTTLED"
)

// ErrorLevel indicates the severity for logging.
type ErrorLevel int

const (
	LevelInfo ErrorLevel = iota
	LevelWarning
	LevelError
	LevelCritical
	LevelFatal
)

func (l ErrorLevel) String() string {
	switch l {
	case LevelInfo:
		return "INFO"
	case LevelWarning:
		return "WARNING"
	case LevelError:
		return "ERROR"
	case LevelCritical:
		return "CRITICAL"
	case LevelFatal:
		return "FATAL"
	default:
		return "UNKNOWN"
	}
}

// AppError is the unified error type across all modules.
type AppError struct {
	Code      ErrorCode  `json:"code"`
	Message   string     `json:"message"`
	cause     error      // internal, not serialized
	RequestID string     `json:"request_id,omitempty"`
	TraceID   string     `json:"trace_id,omitempty"`
	Retryable bool       `json:"-"`
	Level     ErrorLevel `json:"-"`
}

func (e *AppError) Error() string {
	if e.RequestID != "" {
		return fmt.Sprintf("[%s] %s (request=%s)", e.Code, e.Message, e.RequestID)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error {
	return e.cause
}

// New creates a new AppError.
func New(code ErrorCode, msg string, cause error) *AppError {
	return &AppError{
		Code:      code,
		Message:   msg,
		cause:     cause,
		Retryable: defaultRetryable(code),
		Level:     defaultLevel(code),
	}
}

// Wrap wraps an existing error into an AppError, preserving the original code.
func Wrap(err error, code ErrorCode, msg string) *AppError {
	if err == nil {
		return nil
	}
	var appErr *AppError
	if errors.As(err, &appErr) && appErr != nil {
		// Preserve original code, add message context
		return &AppError{
			Code:      appErr.Code,
			Message:   fmt.Sprintf("%s: %s", msg, appErr.Message),
			cause:     appErr.cause,
			RequestID: appErr.RequestID,
			TraceID:   appErr.TraceID,
			Retryable: appErr.Retryable,
			Level:     appErr.Level,
		}
	}
	return New(code, fmt.Sprintf("%s: %v", msg, err), err)
}

// WithRequestID sets the request_id on the error (fluent API).
func (e *AppError) WithRequestID(id string) *AppError {
	e.RequestID = id
	return e
}

// WithTraceID sets the trace_id on the error (fluent API).
func (e *AppError) WithTraceID(id string) *AppError {
	e.TraceID = id
	return e
}

// HTTPStatus maps error codes to HTTP status codes.
func (e *AppError) HTTPStatus() int {
	switch e.Code {
	case ErrInvalidParam, ErrPromptOptimization:
		return 400
	case ErrRequestBodyTooLarge:
		return 413
	case ErrUnauthorized:
		return 401
	case ErrForbidden, ErrPromptInjection:
		return 403
	case ErrNotFound, ErrModelNotFound:
		return 404
	case ErrNoCandidateModel:
		return 400
	case ErrRoutingDisabled:
		return 503
	case ErrBudgetExceeded:
		return 402
	case ErrBudgetConflict:
		return 409
	case ErrProviderRateLimited, ErrLoginThrottled:
		return 429
	case ErrProviderUnavailable, ErrProviderTimeout:
		return 503
	default:
		return 500
	}
}

func defaultRetryable(code ErrorCode) bool {
	switch code {
	case ErrProviderTimeout, ErrProviderRateLimited, ErrProviderUnavailable, ErrBudgetConflict, ErrLoginThrottled:
		return true
	default:
		return false
	}
}

func defaultLevel(code ErrorCode) ErrorLevel {
	switch code {
	case ErrUnauthorized, ErrForbidden, ErrInvalidParam, ErrNotFound, ErrBudgetExceeded:
		return LevelInfo
	case ErrProviderTimeout, ErrProviderRateLimited, ErrPromptOptimization, ErrLoginThrottled:
		return LevelWarning
	case ErrProviderUnavailable, ErrQualityFailed, ErrNoCandidateModel, ErrRoutingDisabled:
		return LevelError
	case ErrPromptInjection, ErrInternal:
		return LevelCritical
	default:
		return LevelError
	}
}
