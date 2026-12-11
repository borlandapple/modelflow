package paygcommon_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/siliconflowpayg"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	providerretry "github.com/modelflow/modelflow/internal/provider/retry"
	"github.com/modelflow/modelflow/internal/provider/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// TestPaygAdapterRetriesRateLimit 用真实适配器 + mock 429 验证出站重试：
// 第一次 429（带 Retry-After），第二次 200，调用方应拿到成功结果。
func TestPaygAdapterRetriesRateLimit(t *testing.T) {
	old := providerretry.DefaultPolicy()
	providerretry.SetDefaultPolicy(providerretry.Policy{
		MaxAttempts: 2, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond,
	})
	t.Cleanup(func() { providerretry.SetDefaultPolicy(old) })

	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&attempts, 1)
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"rate limited","type":"rate_limit_error"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok-after-retry"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`))
	}))
	defer srv.Close()

	p := siliconflowpayg.New(srv.URL, 5*time.Second)
	res, err := p.Execute(context.Background(), types.ProviderRequest{
		Model:    "Qwen/Qwen3-8B",
		Messages: []types.Message{{Role: "user", Content: "hi"}},
	}, iface.Credentials{APIKey: "sk-test"})
	if err != nil {
		t.Fatalf("execute after 429: %v", err)
	}
	if res.Content != "ok-after-retry" {
		t.Fatalf("content = %q", res.Content)
	}
	if got := atomic.LoadInt32(&attempts); got != 2 {
		t.Fatalf("upstream attempts = %d, want 2", got)
	}
}

// TestPaygAdapterNoRetryOnAuthError 验证 401 不重试。
func TestPaygAdapterNoRetryOnAuthError(t *testing.T) {
	old := providerretry.DefaultPolicy()
	providerretry.SetDefaultPolicy(providerretry.Policy{
		MaxAttempts: 3, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond,
	})
	t.Cleanup(func() { providerretry.SetDefaultPolicy(old) })

	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key","type":"authentication_error"}}`))
	}))
	defer srv.Close()

	p := siliconflowpayg.New(srv.URL, 5*time.Second)
	_, err := p.Execute(context.Background(), types.ProviderRequest{
		Model:    "Qwen/Qwen3-8B",
		Messages: []types.Message{{Role: "user", Content: "hi"}},
	}, iface.Credentials{APIKey: "sk-bad"})
	if err == nil {
		t.Fatal("expected auth error")
	}
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrAuthFailed {
		t.Fatalf("error = %v, want auth failed", err)
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Fatalf("upstream attempts = %d, want 1 (no retry on 401)", got)
	}
}

// TestRetryPolicyDisabledByDefault 保证未配置时行为与旧版一致（零重试）。
func TestRetryPolicyDisabledByDefault(t *testing.T) {
	old := providerretry.DefaultPolicy()
	providerretry.SetDefaultPolicy(providerretry.Policy{})
	t.Cleanup(func() { providerretry.SetDefaultPolicy(old) })

	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = fmt.Fprint(w, `{"error":{"message":"rate limited","type":"rate_limit_error"}}`)
	}))
	defer srv.Close()

	p := siliconflowpayg.New(srv.URL, 5*time.Second)
	_, _ = p.Execute(context.Background(), types.ProviderRequest{
		Model:    "Qwen/Qwen3-8B",
		Messages: []types.Message{{Role: "user", Content: "hi"}},
	}, iface.Credentials{APIKey: "sk-test"})

	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Fatalf("attempts = %d, want 1 with retry disabled", got)
	}
}
