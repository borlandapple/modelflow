package response

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestSuccessList(t *testing.T) {
	rec := httptest.NewRecorder()
	SuccessList(rec, []string{"a", "b"}, 42)

	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Items []string `json:"items"`
			Total int64    `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if body.Code != "OK" || body.Data.Total != 42 || len(body.Data.Items) != 2 {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestSuccessListNilItems(t *testing.T) {
	rec := httptest.NewRecorder()
	SuccessList(rec, nil, 0)
	var body struct {
		Data struct {
			Items []any `json:"items"`
			Total int64 `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data.Items == nil || len(body.Data.Items) != 0 {
		t.Errorf("nil items should render empty array: %s", rec.Body.String())
	}
	if body.Data.Total != 0 {
		t.Errorf("total = %d", body.Data.Total)
	}
}
