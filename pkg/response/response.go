// Package response provides unified HTTP response helpers.
package response

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// genericInternalMessage is the only detail control-plane clients learn about
// a 5xx / unknown error. Internal causes (SQL fragments, file paths, upstream
// response bodies) stay in server logs (M-3).
const genericInternalMessage = "internal server error"

// Response is the unified JSON envelope for all API responses.
type Response struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Success writes a success response with optional JSON-serializable data.
func Success(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, Response{
		Code:    "OK",
		Message: "success",
		Data:    mustMarshal(data),
	})
}

// PagedData is the data payload returned by SuccessList (P2-3).
// Keeping total inside data preserves the existing client envelope contract,
// where the response interceptor unwraps `data` for every request.
type PagedData struct {
	Items any   `json:"items"`
	Total int64 `json:"total"`
}

// SuccessList writes a paginated success response with the item list and its
// total count in one round-trip. Clients can read `data.items` and `data.total`
// without a second /count request.
func SuccessList(w http.ResponseWriter, items any, total int64) {
	if items == nil {
		items = []any{}
	}
	writeJSON(w, http.StatusOK, Response{
		Code:    "OK",
		Message: "success",
		Data:    mustMarshal(PagedData{Items: items, Total: total}),
	})
}

// Created writes a 201 response.
func Created(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusCreated, Response{
		Code:    "OK",
		Message: "created",
		Data:    mustMarshal(data),
	})
}

// Fail writes an error response with the appropriate HTTP status.
//
// Only stable 4xx AppError messages are echoed to clients. 5xx AppErrors and
// unknown/plain errors are reduced to a generic message so SQL fragments, file
// paths and upstream response bodies never leak through the control plane
// (M-3). Full error detail is logged server-side only. The data plane already
// applies the equivalent policy in gateway/handler.safePublicMessage.
func Fail(w http.ResponseWriter, err error) {
	status, code, message := publicError(err)
	if message == genericInternalMessage {
		// Log the real cause for operators; the client sees only the generic text.
		slog.Error("control plane request failed", "error", err)
	}
	writeJSON(w, status, Response{
		Code:    code,
		Message: message,
	})
}

// publicError maps err to a client-safe (status, code, message) triple.
func publicError(err error) (int, string, string) {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) && appErr != nil {
		status := appErr.HTTPStatus()
		if status >= 400 && status < 500 {
			return status, string(appErr.Code), appErr.Message
		}
		return status, string(appErr.Code), genericInternalMessage
	}
	return http.StatusInternalServerError, string(apperrors.ErrInternal), genericInternalMessage
}

// FailWithStatus writes an error response with explicit HTTP status.
func FailWithStatus(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, Response{
		Code:    code,
		Message: message,
	})
}

func writeJSON(w http.ResponseWriter, status int, resp Response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func mustMarshal(data any) json.RawMessage {
	if data == nil {
		return nil
	}
	b, err := json.Marshal(data)
	if err != nil {
		return json.RawMessage(`null`)
	}
	return b
}
