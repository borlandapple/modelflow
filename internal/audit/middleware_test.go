package audit_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/audit"
	"github.com/modelflow/modelflow/internal/audit/service"
	"github.com/modelflow/modelflow/internal/audit/types"
)

type fakeWriter struct{ inputs []service.Input }

func (f *fakeWriter) Write(_ context.Context, in service.Input) error {
	f.inputs = append(f.inputs, in)
	return nil
}
func (f *fakeWriter) WriteBestEffort(ctx context.Context, in service.Input) { _ = f.Write(ctx, in) }

func TestWithAuditRecordsSuccessfulRequest(t *testing.T) {
	fw := &fakeWriter{}
	h := audit.WithAudit(fw)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audit.Enrich(r, func(m *types.Meta) {
			m.ActorUserID = "user-1"
			m.Before = map[string]any{"password": "secret123"}
		})
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	r := httptest.NewRequest(http.MethodPost, "/api/v1/api-keys", strings.NewReader(`{}`))
	r.RemoteAddr = "10.0.0.5:1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if len(fw.inputs) != 1 {
		t.Fatalf("expected 1 audit input, got %d", len(fw.inputs))
	}
	in := fw.inputs[0]
	if in.EventCode != types.EventAPIKeyCreated || in.Result != types.ResultSuccess || in.StatusCode != 201 {
		t.Errorf("unexpected audit input: %+v", in)
	}
	if in.SourceIP != "10.0.0.5:1234" {
		t.Errorf("source ip not captured: %s", in.SourceIP)
	}
}

func TestWithAuditLoginFailureCode(t *testing.T) {
	fw := &fakeWriter{}
	h := audit.WithAudit(fw)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"admin@example.com"}`))
	h.ServeHTTP(httptest.NewRecorder(), r)

	if len(fw.inputs) != 1 {
		t.Fatalf("expected 1 audit input, got %d", len(fw.inputs))
	}
	in := fw.inputs[0]
	if in.EventCode != types.EventLoginFailure || in.Result != types.ResultDenied {
		t.Errorf("unexpected login failure audit: %+v", in)
	}
	if in.ActorEmail != "admin@example.com" {
		t.Errorf("login email not captured: %q", in.ActorEmail)
	}
}

func TestWithAuditCapturesSanitizableSnapshotAndRestoresBody(t *testing.T) {
	fw := &fakeWriter{}
	h := audit.WithAudit(fw)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// handler 必须仍能读到完整 body。
		buf := make([]byte, 256)
		n, _ := r.Body.Read(buf)
		if !strings.Contains(string(buf[:n]), "PlainTextProbe123!") {
			t.Errorf("request body not restored correctly: %q", string(buf[:n]))
		}
		w.WriteHeader(http.StatusOK)
	}))
	r := httptest.NewRequest(http.MethodPost, "/api/v1/users",
		strings.NewReader(`{"email":"probe@example.com","password":"PlainTextProbe123!"}`))
	h.ServeHTTP(httptest.NewRecorder(), r)

	if len(fw.inputs) != 1 {
		t.Fatalf("expected 1 audit input, got %d", len(fw.inputs))
	}
	in := fw.inputs[0]
	if in.EventCode != types.EventUserCreated || in.Severity != types.SeverityHigh {
		t.Errorf("unexpected event mapping: %+v", in)
	}
	snapshot, ok := in.After.(map[string]any)
	if !ok || snapshot["password"] != "PlainTextProbe123!" {
		t.Errorf("snapshot not captured before sanitization: %+v", in.After)
	}
}

// F0-2: 审计快照读取上限不得成为请求体上限。超过 64KB 的合法写请求
// 必须被完整还原给 handler，否则模板/批量规则等请求会 JSON 解析失败。
func TestWithAuditRestoresBodyLargerThanSnapshotLimit(t *testing.T) {
	fw := &fakeWriter{}
	const tail = "SENTINEL_AT_END_OF_LARGE_BODY"
	payload := `{"email":"large@example.com","content":"` + strings.Repeat("x", 100*1024) + tail + `"}`

	h := audit.WithAudit(fw)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read restored body: %v", err)
		}
		if !strings.HasSuffix(string(got), tail+`"}`) {
			t.Errorf("request body truncated: len=%d, tail=%q", len(got), string(got[len(got)-80:]))
		}
		w.WriteHeader(http.StatusOK)
	}))
	r := httptest.NewRequest(http.MethodPost, "/api/v1/prompts/templates", strings.NewReader(payload))
	h.ServeHTTP(httptest.NewRecorder(), r)

	if len(fw.inputs) != 1 {
		t.Fatalf("expected 1 audit input, got %d", len(fw.inputs))
	}
	// 快照因超过 64KB 未解析出结构化字段，但审计记录仍须生成。
	if in := fw.inputs[0]; in.StatusCode != http.StatusOK {
		t.Errorf("unexpected audit status: %+v", in)
	}
}

func TestWithAuditSkipsNonManagementPaths(t *testing.T) {
	fw := &fakeWriter{}
	h := audit.WithAudit(fw)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, p := range []string{"/health", "/v1/chat/completions", "/api/v1/config/public"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, p, nil))
	}
	if len(fw.inputs) != 0 {
		t.Errorf("unexpected audit records for non-management paths: %d", len(fw.inputs))
	}
}

func TestWithAuditSkipFlag(t *testing.T) {
	fw := &fakeWriter{}
	h := audit.WithAudit(fw)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audit.Enrich(r, func(m *types.Meta) { m.Skip = true })
		w.WriteHeader(http.StatusOK)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/models", nil))
	if len(fw.inputs) != 0 {
		t.Errorf("Skip should suppress generic record, got %d", len(fw.inputs))
	}
}
