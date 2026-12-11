package tracing

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNormalizeEndpoint(t *testing.T) {
	cases := map[string]string{
		"":                                  "http://localhost:4318/v1/traces",
		"localhost:4318":                    "http://localhost:4318/v1/traces",
		"http://tempo:4318":                 "http://tempo:4318/v1/traces",
		"http://tempo:4318/v1/traces":       "http://tempo:4318/v1/traces",
		"https://collector.example/traces/": "https://collector.example/traces/",
	}
	for in, want := range cases {
		if got := normalizeEndpoint(in); got != want {
			t.Errorf("normalizeEndpoint(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseTraceparent(t *testing.T) {
	valid := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	r := ParseTraceparent(valid)
	if r == nil {
		t.Fatal("valid traceparent rejected")
	}
	if got := hex.EncodeToString(r.TraceID[:]); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("trace id = %s", got)
	}
	if r.Flags != 1 {
		t.Errorf("flags = %d", r.Flags)
	}
	for _, bad := range []string{"", "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01", "00-short-bad-01", "00-" + strings.Repeat("0", 32) + "-00f067aa0ba902b7-01"} {
		if ParseTraceparent(bad) != nil {
			t.Errorf("malformed traceparent accepted: %q", bad)
		}
	}
}

func TestSamplingBoundary(t *testing.T) {
	tr := &Tracer{sampleRate: 0.5}
	low := [16]byte{}
	low[15] = 0x01 // very small → sampled
	high := [16]byte{}
	high[8] = 0xff // after mask the top bit is still high → >= half → not sampled
	if !tr.shouldSample(low) {
		t.Error("low trace id should be sampled")
	}
	if tr.shouldSample(high) {
		t.Error("high trace id should not be sampled")
	}
	if (&Tracer{sampleRate: 0}).shouldSample(low) {
		t.Error("rate=0 should sample nothing")
	}
	if !(&Tracer{sampleRate: 1}).shouldSample(high) {
		t.Error("rate=1 should sample everything")
	}
}

// TestDisabledTracerIsNoop verifies nil tracer returns ctx unchanged and a
// noop span whose methods never panic.
func TestDisabledTracerIsNoop(t *testing.T) {
	var tr *Tracer
	if tr.Enabled() {
		t.Fatal("nil tracer must be disabled")
	}
	ctx := context.WithValue(context.Background(), ctxKey(99), "sentinel")
	got, span := tr.Start(ctx, "anything")
	if got != ctx {
		t.Error("disabled tracer changed the context")
	}
	span.SetAttr("k", "v")
	span.SetAttrInt("n", 1)
	span.AddEvent("e")
	span.RecordError(io.EOF)
	span.End()
	if Traceparent(span) != "" {
		t.Error("noop span must not produce a traceparent")
	}
}

// TestOTLPExportAndPropagation verifies a full span is exported as OTLP JSON
// and that child spans inherit the parent trace ID (request_id attribute).
func TestOTLPExportAndPropagation(t *testing.T) {
	received := make(chan otlpPayload, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/traces" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("content type = %s", ct)
		}
		var p otlpPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Errorf("decode: %v", err)
		}
		received <- p
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	tr := New(srv.URL, "test-svc", true, 1, time.Second)
	if tr == nil {
		t.Fatal("enabled tracer is nil")
	}
	defer tr.Shutdown(context.Background())

	ctx, root := tr.Start(context.Background(), "http.server",
		Attr{Key: "request.id", Value: "req-123"})
	root.SetAttrInt("status_code", 200)
	childCtx, child := tr.Start(ctx, "provider.execute", Attr{Key: "provider.id", Value: "volc_payg"})
	child.End()
	root.End()

	// Force a flush via shutdown.
	flushCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := tr.Shutdown(flushCtx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	var p otlpPayload
	select {
	case p = <-received:
	case <-time.After(2 * time.Second):
		t.Fatal("no OTLP payload received")
	}
	if len(p.ResourceSpans) == 0 || len(p.ResourceSpans[0].ScopeSpans) == 0 {
		t.Fatal("empty resource spans")
	}
	spans := p.ResourceSpans[0].ScopeSpans[0].Spans
	if len(spans) != 2 {
		t.Fatalf("span count = %d, want 2", len(spans))
	}
	var rootSpan, childSpan *otlpSpan
	for i := range spans {
		switch spans[i].Name {
		case "http.server":
			rootSpan = &spans[i]
		case "provider.execute":
			childSpan = &spans[i]
		}
	}
	if rootSpan == nil || childSpan == nil {
		t.Fatal("missing root or child span")
	}
	if rootSpan.TraceID != childSpan.TraceID || len(rootSpan.TraceID) != 32 {
		t.Errorf("trace ids differ or invalid: %q / %q", rootSpan.TraceID, childSpan.TraceID)
	}
	if childSpan.ParentSpanID != rootSpan.SpanID {
		t.Errorf("child parent = %q, want root span %q", childSpan.ParentSpanID, rootSpan.SpanID)
	}
	foundReq := false
	for _, a := range rootSpan.Attributes {
		if a.Key == "request.id" && a.Value.StringValue != nil && *a.Value.StringValue == "req-123" {
			foundReq = true
		}
	}
	if !foundReq {
		t.Error("request.id attribute missing")
	}
	_ = childCtx // ctx propagation exercised via parent inheritance above
}

func TestWithTracingDisabledIsIdentity(t *testing.T) {
	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true })
	var tr *Tracer
	h := WithTracing(tr)(inner)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
	if !called {
		t.Error("inner handler not called")
	}
}

func TestWithTracingEnabledSetsHeader(t *testing.T) {
	var mu sync.Mutex
	seenHeader := ""
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenHeader = w.Header().Get("traceparent")
		mu.Unlock()
	})
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
	}))
	defer sink.Close()
	tr := New(sink.URL, "svc", true, 1, time.Second)
	defer tr.Shutdown(context.Background())
	h := WithTracing(tr)(inner)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	h.ServeHTTP(httptest.NewRecorder(), req)
	mu.Lock()
	defer mu.Unlock()
	if !strings.HasPrefix(seenHeader, "00-4bf92f3577b34da6a3ce929d0e0e4736-") {
		t.Errorf("traceparent not propagated: %q", seenHeader)
	}
}
