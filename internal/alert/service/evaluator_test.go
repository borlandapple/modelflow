package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	atypes "github.com/modelflow/modelflow/internal/alert/types"
)

// --- fake data source ---

type fakeData struct {
	budgets    []atypes.BudgetSnapshot
	providers  []atypes.ProviderSnapshot
	cost       float64
	cacheHit   float64
	cacheOK    bool
	misjudge   float64
	misjudgeOK bool
}

func (f *fakeData) Budgets(context.Context) ([]atypes.BudgetSnapshot, error)   { return f.budgets, nil }
func (f *fakeData) Providers() []atypes.ProviderSnapshot                       { return f.providers }
func (f *fakeData) CostInWindow(context.Context, string, int) (float64, error) { return f.cost, nil }
func (f *fakeData) CacheHitRatio() (float64, bool)                             { return f.cacheHit, f.cacheOK }
func (f *fakeData) RoutingMisjudgeRatio() (float64, bool)                      { return f.misjudge, f.misjudgeOK }

// --- fake emitter ---

type fakeEmitter struct{ events []*atypes.Event }

func (e *fakeEmitter) EmitAlert(_ context.Context, ev *atypes.Event, _ *atypes.Rule) error {
	e.events = append(e.events, ev)
	return nil
}

func TestEvalBudgetThreshold(t *testing.T) {
	data := &fakeData{budgets: []atypes.BudgetSnapshot{
		{TenantID: "t1", MonthlyLimit: 100, CurrentBalance: 5, Used: 95, Status: "active"},  // 95%
		{TenantID: "t2", MonthlyLimit: 100, CurrentBalance: 50, Used: 50, Status: "active"}, // 50%
	}}
	rule := &atypes.Rule{ID: "r1", Kind: atypes.KindBudgetThreshold, Threshold: 0.9, CooldownMinutes: 60}
	// 用 EvaluateNow 的纯判定路径：直接调内部 evalBudget。
	evs, err := (&Evaluator{data: data}).evalBudget(context.Background(), rule, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 || evs[0].TenantID != "t1" || evs[0].Severity != atypes.SeverityWarning {
		t.Fatalf("unexpected events: %+v", evs)
	}
}

func TestEvalBudgetCritical(t *testing.T) {
	data := &fakeData{budgets: []atypes.BudgetSnapshot{
		{TenantID: "t1", MonthlyLimit: 100, Used: 100, Status: "active"},
	}}
	evs, _ := (&Evaluator{data: data}).evalBudget(context.Background(),
		&atypes.Rule{Kind: atypes.KindBudgetThreshold, Threshold: 0.9}, time.Now())
	if len(evs) != 1 || evs[0].Severity != atypes.SeverityCritical {
		t.Fatalf("expected critical event, got %+v", evs)
	}
}

func TestEvalProviderHealth(t *testing.T) {
	data := &fakeData{providers: []atypes.ProviderSnapshot{
		{ProviderID: "p1", ProviderName: "火山", Health: "healthy", Circuit: "CLOSED"},
		{ProviderID: "p2", ProviderName: "DeepSeek", Health: "unhealthy", Circuit: "OPEN", ConsecutiveFailures: 3},
	}}
	evs, _ := (&Evaluator{data: data}).evalProviderHealth(
		&atypes.Rule{Kind: atypes.KindProviderHealth, Threshold: 1}, time.Now())
	if len(evs) != 1 || evs[0].Dimensions["provider_id"] != "p2" {
		t.Fatalf("unexpected: %+v", evs)
	}
	// 阈值过滤：指定 p1 时不应触发。
	evs, _ = (&Evaluator{data: data}).evalProviderHealth(
		&atypes.Rule{Kind: atypes.KindProviderHealth, Threshold: 1, ProviderID: "p1"}, time.Now())
	if len(evs) != 0 {
		t.Fatalf("p1 should be healthy: %+v", evs)
	}
}

func TestEvalCacheAndRouting(t *testing.T) {
	data := &fakeData{cacheHit: 0.02, cacheOK: true, misjudge: 0.30, misjudgeOK: true}
	evs, _ := (&Evaluator{data: data}).evalCacheHit(
		&atypes.Rule{Kind: atypes.KindCacheHitAnomaly, Threshold: 0.05}, time.Now())
	if len(evs) != 1 {
		t.Fatalf("cache anomaly not fired: %+v", evs)
	}
	evs, _ = (&Evaluator{data: data}).evalRoutingMisjudge(
		&atypes.Rule{Kind: atypes.KindRoutingMisjudge, Threshold: 0.15}, time.Now())
	if len(evs) != 1 {
		t.Fatalf("routing misjudge not fired: %+v", evs)
	}
	// 无数据不触发。
	(&Evaluator{data: &fakeData{}}).evalCacheHit(
		&atypes.Rule{Kind: atypes.KindCacheHitAnomaly, Threshold: 0.05}, time.Now())
}

func TestWebhookNotifierSend(t *testing.T) {
	received := make(chan []byte, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("bad request: %s %s", r.Method, r.Header.Get("Content-Type"))
		}
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		received <- buf[:n]
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	n := NewWebhookNotifier(nil, time.Second)
	if err := n.Send(context.Background(), srv.URL, &atypes.WebhookPayload{
		Event: "alert.fired", RuleID: "r1", Severity: "warning", Message: "test",
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case body := <-received:
		if len(body) == 0 {
			t.Error("empty webhook body")
		}
	case <-time.After(time.Second):
		t.Fatal("no webhook received")
	}
	// 非 2xx 应报错（触发 Worker 重试）。
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	if err := n.Send(context.Background(), bad.URL, &atypes.WebhookPayload{}); err == nil {
		t.Error("expected error on 500")
	}
}

func TestWebhookNotifierEmptyURL(t *testing.T) {
	n := NewWebhookNotifier(nil, time.Second)
	if err := n.Send(context.Background(), "", &atypes.WebhookPayload{}); err == nil {
		t.Error("empty url should fail")
	}
}

func TestWebhookNotifierRejectsUnsafeURL(t *testing.T) {
	n := NewWebhookNotifier(nil, time.Second)
	for _, u := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://100.100.100.200/latest/meta-data",
		"http://[fd00:ec2::254]/",
		"file:///etc/passwd",
		"https://user:pass@example.com/hook",
	} {
		if err := n.Send(context.Background(), u, &atypes.WebhookPayload{}); err == nil {
			t.Errorf("unsafe webhook URL %q was not rejected", u)
		}
	}
}

func TestRuleKindValid(t *testing.T) {
	if !atypes.KindBudgetThreshold.Valid() || atypes.RuleKind("bogus").Valid() {
		t.Error("kind validation wrong")
	}
	if atypes.RuleKind("").Valid() {
		t.Error("empty kind should be invalid")
	}
}
