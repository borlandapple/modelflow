// Package gateway provides HTTP server implementation.
package gateway_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelflow/modelflow/internal/gateway"
)

// F2-10：配置 MetricsToken 后 /metrics 必须要求 Bearer，否则 401。
func TestMetricsTokenProtection(t *testing.T) {
	cfg := testConfig()
	cfg.Observability.MetricsEnabled = true
	cfg.Observability.MetricsPath = "/metrics"
	cfg.Observability.MetricsToken = "s3cr3t-metrics-token"

	srv := gateway.NewServer(cfg)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 无 token → 401
	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no-token /metrics status = %d, want 401", resp.StatusCode)
	}

	// 错误 token → 401
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/metrics", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong-token /metrics status = %d, want 401", resp.StatusCode)
	}

	// 正确 token → 200
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/metrics", nil)
	req.Header.Set("Authorization", "Bearer s3cr3t-metrics-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid-token /metrics status = %d, want 200", resp.StatusCode)
	}
}
