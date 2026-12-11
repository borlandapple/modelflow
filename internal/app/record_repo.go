package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// defaultTenantID 是 dev 环境默认租户（与 migrations/seed_admin.sql 保持一致）。
const defaultTenantID = "00000000-0000-0000-0000-000000000001"

// RequestRecorder writes request/call audit records.
// Recording failures never affect the user response — they only log warnings.
type RequestRecorder struct {
	db *database.DB
}

// NewRequestRecorder creates a recorder backed by the given DB.
func NewRequestRecorder(db *database.DB) *RequestRecorder {
	return &RequestRecorder{db: db}
}

// RequestRecord is the in-flight handle for a request_records row.
type RequestRecord struct {
	ID        string
	RequestID string
	StartedAt time.Time
}

// Start inserts a new request_records row with status 'processing'.
// Returns nil when recording is unavailable (recording is best-effort).
func (r *RequestRecorder) Start(ctx context.Context, tenantID, apiKeyID, requestID string) *RequestRecord {
	if r.db == nil || requestID == "" {
		return nil
	}
	if tenantID == "" {
		tenantID = defaultTenantID
	}

	const query = `
		INSERT INTO request_records (tenant_id, api_key_id, request_id, status, started_at)
		VALUES ($1, NULLIF($2, '')::uuid, $3, 'processing', NOW())
		RETURNING id::text, started_at`

	rec := &RequestRecord{RequestID: requestID}
	err := r.db.QueryRowContext(ctx, query, tenantID, apiKeyID, requestID).Scan(&rec.ID, &rec.StartedAt)
	if err != nil {
		slog.Warn("failed to create request record", "request_id", requestID, "error", err)
		return nil
	}
	return rec
}

// Finish updates the request record with terminal status and error details.
func (r *RequestRecorder) Finish(ctx context.Context, rec *RequestRecord, status, errorCode, errorMessage string) {
	if r == nil || rec == nil || r.db == nil {
		return
	}

	const query = `
		UPDATE request_records
		SET status = $2,
		    error_code = NULLIF($3, ''),
		    error_message = NULLIF($4, ''),
		    completed_at = NOW(),
		    total_duration_ms = $5
		WHERE id = $1`

	durationMs := int(time.Since(rec.StartedAt).Milliseconds())
	if _, err := r.db.ExecContext(ctx, query, rec.ID, status, errorCode, errorMessage, durationMs); err != nil {
		slog.Warn("failed to finish request record", "request_id", rec.RequestID, "error", err)
	}
}

// CallRecordInput describes a single provider call attempt.
type CallRecordInput struct {
	RequestRecordID  string
	RouterDecisionID string // router_decisions UUID; empty when not AUTO-routed
	ParentCallID     string // call_records UUID; set on quality-triggered upgrade attempts
	ProviderID       string
	ModelID          string // model_registry UUID; empty when routed outside the registry
	AttemptNumber    int    // 1-based; defaults to 1
	CallType         string // primary | upgrade | retry
	Status           string // succeeded | failed | timeout | stream_interrupted
	InputTokens      int
	OutputTokens     int
	TotalTokens      int
	LatencyMs        int64
	StartedAt        time.Time
}

// RecordCall inserts a call_records row and returns its UUID.
// Returns "" when the record cannot be written (best-effort) or when the
// request was routed outside the model registry.
func (r *RequestRecorder) RecordCall(ctx context.Context, in CallRecordInput) string {
	if r == nil || r.db == nil || in.RequestRecordID == "" || in.ModelID == "" || in.ProviderID == "" {
		return ""
	}
	if in.CallType == "" {
		in.CallType = "primary"
	}
	attempt := in.AttemptNumber
	if attempt < 1 {
		attempt = 1
	}
	startedAt := in.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now()
	}

	const query = `
		INSERT INTO call_records (
			request_record_id, router_decision_id, parent_call_id, provider_id, model_id, attempt_number,
			call_type, status,
			input_tokens, output_tokens, total_tokens, latency_ms, started_at, completed_at
		) VALUES ($1, NULLIF($2, '')::uuid, NULLIF($3, '')::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NOW())
		RETURNING id::text`

	var callID string
	err := r.db.QueryRowContext(ctx, query,
		in.RequestRecordID, in.RouterDecisionID, in.ParentCallID, in.ProviderID, in.ModelID, attempt,
		in.CallType, in.Status,
		in.InputTokens, in.OutputTokens, in.TotalTokens, int(in.LatencyMs), startedAt,
	).Scan(&callID)
	if err != nil {
		slog.Warn("failed to insert call record",
			"request_id", in.RequestRecordID, "provider_id", in.ProviderID, "error", err)
		return ""
	}
	return callID
}

// callStatus converts an error into the call_records.status enum value.
func callStatus(err error) string {
	if err == nil {
		return "succeeded"
	}
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		switch appErr.Code {
		case apperrors.ErrProviderTimeout:
			return "timeout"
		}
	}
	return "failed"
}

// errorInfo extracts (code, message) from an error for request_records.
func errorInfo(err error) (string, string) {
	if err == nil {
		return "", ""
	}
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		return string(appErr.Code), appErr.Message
	}
	return "INTERNAL_ERROR", err.Error()
}
