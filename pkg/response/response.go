// Package response provides unified HTTP response helpers.
package response

import (
	"encoding/json"
	"net/http"

	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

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

// Fail writes an AppError response with the appropriate HTTP status.
func Fail(w http.ResponseWriter, err error) {
	var appErr *apperrors.AppError
	if e, ok := err.(*apperrors.AppError); ok {
		appErr = e
	} else {
		appErr = apperrors.New(apperrors.ErrInternal, err.Error(), err)
	}

	writeJSON(w, appErr.HTTPStatus(), Response{
		Code:    string(appErr.Code),
		Message: appErr.Message,
	})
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
