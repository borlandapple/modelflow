package metrics

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestCounterGaugeHistogram(t *testing.T) {
	reg := NewRegistry()
	c := NewCounterVec("mf_test_counter_total", "test counter", "kind")
	g := NewGaugeVec("mf_test_gauge", "test gauge")
	h := NewHistogramVec("mf_test_hist", "test hist", []float64{0.1, 0.5, 1})
	reg.MustRegister(c)
	reg.MustRegister(g)
	reg.MustRegister(h)

	c.With("a").Inc()
	c.With("a").Add(2)
	c.With("b").Inc()
	g.With().Set(3.5)
	g.With().Dec()
	h.With().Observe(0.05)
	h.With().Observe(0.3)
	h.With().Observe(2)

	if got := CounterValue(c, "a"); got != 3 {
		t.Errorf("counter a = %v, want 3", got)
	}
	if got := GaugeValue(g); got != 2.5 {
		t.Errorf("gauge = %v, want 2.5", got)
	}
	if got := HistogramCount(h); got != 3 {
		t.Errorf("histogram count = %v, want 3", got)
	}
	// Negative counter additions are ignored.
	c.With("neg").Add(-5)
	if got := CounterValue(c, "neg"); got != 0 {
		t.Errorf("negative counter = %v, want 0", got)
	}

	var buf bytes.Buffer
	reg.Write(&buf)
	out := buf.String()
	for _, want := range []string{
		"# HELP mf_test_counter_total test counter",
		"# TYPE mf_test_counter_total counter",
		`mf_test_counter_total{kind="a"} 3`,
		`mf_test_counter_total{kind="b"} 1`,
		"# TYPE mf_test_gauge gauge",
		"mf_test_gauge 2.5",
		`mf_test_hist_bucket{le="0.1"} 1`,
		`mf_test_hist_bucket{le="0.5"} 2`,
		`mf_test_hist_bucket{le="1"} 2`,
		"mf_test_hist_sum 2.35",
		"mf_test_hist_count 3",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("exposition missing %q\n---\n%s", want, out)
		}
	}
}

func TestRegistryRejectsDuplicate(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(NewCounterVec("dup", "help"))
	if err := reg.Register(NewCounterVec("dup", "help2")); err == nil {
		t.Fatal("duplicate registration should fail")
	}
}

func TestHandlerContentTypeAndRuntimeMetrics(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	Handler(nil).ServeHTTP(rec, req)

	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "version=0.0.4") {
		t.Errorf("content-type = %q, want Prometheus 0.0.4", ct)
	}
	out := rec.Body.String()
	for _, want := range []string{
		"# TYPE go_goroutines gauge",
		"# TYPE go_memstats_alloc_bytes gauge",
		"# TYPE modelflow_http_requests_total counter",
		"# TYPE modelflow_http_request_duration_seconds histogram",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("metrics output missing %q", want)
		}
	}
}

func TestWithHTTPMetrics(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("/items/", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) })
	wrapped := WithHTTPMetrics(mux)

	healthBefore := CounterValue(HTTPRequestsTotal, "GET", "/health", "200")
	notFoundBefore := CounterValue(HTTPRequestsTotal, "GET", "/items/:id", "404")

	wrapped.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
	wrapped.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
	// normalisePath collapses the UUID so no per-request label is created.
	wrapped.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/items/550e8400-e29b-41d4-a716-446655440000", nil))

	if got := CounterValue(HTTPRequestsTotal, "GET", "/health", "200") - healthBefore; got != 2 {
		t.Errorf("health increment = %v, want 2", got)
	}
	if got := CounterValue(HTTPRequestsTotal, "GET", "/items/:id", "404") - notFoundBefore; got != 1 {
		t.Errorf("404 increment = %v, want 1", got)
	}
	if got := HistogramCount(HTTPRequestDurationSeconds, "GET", "/health"); got < 2 {
		t.Errorf("duration samples = %v, want >= 2", got)
	}

	var buf bytes.Buffer
	Default().Write(&buf)
	out := buf.String()
	if strings.Contains(out, "550e8400-e29b-41d4-a716-446655440000") {
		t.Errorf("raw identifier leaked into metric label: %s", out)
	}
}

func TestNormalisePath(t *testing.T) {
	cases := map[string]string{
		"/":                                    "/",
		"/health":                              "/health",
		"/api/v1/users/123":                    "/api/v1/users/:id",
		"/api/v1/orders/550e8400e29b41d4a716446655440000": "/api/v1/orders/:id",
		"/v1/models/qwen3.5:9b":                "/v1/models/qwen3.5:9b",
	}
	for in, want := range cases {
		if got := normalisePath(in); got != want {
			t.Errorf("normalisePath(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestVecSeriesCap verifies the cardinality guard: once a vector reaches
// maxSeries, new label combinations fold into a single ":overflow" series
// instead of growing the map without bound (memory-exhaustion protection).
func TestVecSeriesCap(t *testing.T) {
	const capN = 3

	c := NewCounterVec("cap_counter_test", "help", "k")
	c.maxSeries = capN
	for i := 0; i < capN+5; i++ {
		c.With(strconv.Itoa(i)).Inc()
	}
	if len(c.values) > capN+1 { // cap series + at most one overflow series
		t.Fatalf("counter series = %d, want <= %d", len(c.values), capN+1)
	}
	if got := CounterValue(c, ":overflow"); got < 1 {
		t.Errorf("counter overflow not recorded, got %v", got)
	}

	g := NewGaugeVec("cap_gauge_test", "help", "k")
	g.maxSeries = capN
	for i := 0; i < capN+5; i++ {
		g.With(strconv.Itoa(i)).Set(float64(i))
	}
	if len(g.values) > capN+1 {
		t.Fatalf("gauge series = %d, want <= %d", len(g.values), capN+1)
	}

	h := NewHistogramVec("cap_hist_test", "help", []float64{0.5}, "k")
	h.maxSeries = capN
	for i := 0; i < capN+5; i++ {
		h.With(strconv.Itoa(i)).Observe(0.1)
	}
	if len(h.values) > capN+1 {
		t.Fatalf("histogram series = %d, want <= %d", len(h.values), capN+1)
	}

	// Default vectors must ship with the guard enabled.
	if HTTPRequestsTotal.maxSeries <= 0 || HTTPRequestDurationSeconds.maxSeries <= 0 {
		t.Fatal("built-in vectors must have cardinality guard enabled")
	}
}

func TestNormalisePathOpaqueSegments(t *testing.T) {
	cases := map[string]string{
		// Long opaque / high-entropy segments collapse to :id.
		"/api/v1/foo/attack-a1b2c3d4e5f6g7h8i9j0": "/api/v1/foo/:id",
		"/v1/models/cHJqZWN0LXNlY3JldC10b2tlbg==":   "/v1/models/:id",
		// Business segments with '.' / ':' or short words stay intact.
		"/v1/models/qwen3.5:9b":     "/v1/models/qwen3.5:9b",
		"/api/v1/routing/decisions": "/api/v1/routing/decisions",
		"/health":                   "/health",
	}
	for in, want := range cases {
		if got := normalisePath(in); got != want {
			t.Errorf("normalisePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEscapeLabelValue(t *testing.T) {
	if got := escapeLabelValue(`a"b\c` + "\n"); got != `a\"b\\c\n` {
		t.Errorf("escape = %q", got)
	}
}
