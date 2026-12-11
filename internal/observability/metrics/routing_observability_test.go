package metrics

import (
	"bytes"
	"strings"
	"testing"
)

// M1：路由可观测指标必须已在 Default registry 注册，且只使用低基标签
// （request_id / decision_id 不能进入标签，避免基数爆炸）。
func TestRoutingObservabilityMetricsRegistered(t *testing.T) {
	RoutingDecisionScore.With("medium", "low").Observe(42)
	RoutingDecisionConfidence.With("medium").Observe(0.5)
	RoutingCorrectionsTotal.With("medium", "model_switch").Inc()

	var buf bytes.Buffer
	Default().Write(&buf)
	out := buf.String()
	for _, want := range []string{
		"# HELP modelflow_routing_decision_task_score",
		"# TYPE modelflow_routing_decision_confidence histogram",
		"# HELP modelflow_routing_corrections_total",
		`modelflow_routing_corrections_total{complexity="medium",correction_type="model_switch"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("exposition missing %q", want)
		}
	}
	if strings.Contains(out, "request_id=") || strings.Contains(out, "decision_id=") {
		t.Fatal("routing metrics must not use high-cardinality request/decision labels")
	}
}
