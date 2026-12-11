package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/observability/tracing"
	qiface "github.com/modelflow/modelflow/internal/quality/interface"
)

// 最小 OTLP JSON 解析结构，仅用于断言 span 名称与属性键是否存在。
type otlpProbe struct {
	ResourceSpans []struct {
		ScopeSpans []struct {
			Spans []struct {
				Name       string `json:"name"`
				Attributes []struct {
					Key   string `json:"key"`
					Value struct {
						StringValue *string `json:"stringValue"`
					} `json:"value"`
				} `json:"attributes"`
			} `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

func TestEvaluateWithTracerEmitsEngineSpan(t *testing.T) {
	type spanOut struct {
		name string
		keys map[string]string
	}
	got := make(chan []spanOut, 1)
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p otlpProbe
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Errorf("decode otlp: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var spans []spanOut
		for _, rs := range p.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				for _, s := range ss.Spans {
					keys := map[string]string{}
					for _, a := range s.Attributes {
						if a.Value.StringValue != nil {
							keys[a.Key] = *a.Value.StringValue
						}
					}
					spans = append(spans, spanOut{name: s.Name, keys: keys})
				}
			}
		}
		got <- spans
		w.WriteHeader(http.StatusOK)
	}))
	defer sink.Close()

	tr := tracing.New(sink.URL, "quality-test", true, 1, time.Second)
	if tr == nil {
		t.Fatal("enabled tracer is nil")
	}
	svc := NewQualityService(nil, 0)
	svc.SetTracer(tr)

	_, err := svc.Evaluate(context.Background(), qiface.QualityRequest{
		RequestID:   "req-quality-1",
		ModelID:     "model-1",
		ModelOutput: "answer",
		OutputFormat: "text",
	})
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := tr.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	var spans []spanOut
	select {
	case spans = <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("no OTLP payload received")
	}

	found := false
	for _, s := range spans {
		if s.name == "quality.engine" {
			found = true
			if s.keys["quality.passed"] == "" {
				t.Errorf("quality.engine missing quality.passed attr: %+v", s.keys)
			}
			if s.keys["quality.score"] == "" {
				t.Errorf("quality.engine missing quality.score attr: %+v", s.keys)
			}
			if s.keys["model.id"] != "model-1" {
				t.Errorf("model.id = %q, want model-1", s.keys["model.id"])
			}
		}
	}
	if !found {
		t.Errorf("quality.engine span not emitted; spans=%+v", spans)
	}
}

func TestEvaluateNilTracerIsSafe(t *testing.T) {
	svc := NewQualityService(nil, 0) // tracer 未注入
	res, err := svc.Evaluate(context.Background(), qiface.QualityRequest{
		ModelOutput: "answer", OutputFormat: "text",
	})
	if err != nil || res == nil {
		t.Fatalf("nil tracer evaluate: res=%+v err=%v", res, err)
	}
}
