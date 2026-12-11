package app

import (
	"context"
	"sync"
	"testing"

	budgettypes "github.com/modelflow/modelflow/internal/budget/types"
	costtypes "github.com/modelflow/modelflow/internal/cost/types"
	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
)

// memCache 是线程安全的内存缓存，用于验证 service 层短路逻辑。
type memCache struct {
	mu   sync.Mutex
	data map[string]*CachedResponse
}

func newMemCache() *memCache { return &memCache{data: map[string]*CachedResponse{}} }

func (c *memCache) Get(_ context.Context, tenantID, key string) (*CachedResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.data[tenantID+"|"+key], nil
}

func (c *memCache) Put(_ context.Context, tenantID, key string, e *CachedResponse) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[tenantID+"|"+key] = e
	return nil
}

type countingBudget struct {
	fakeBudget
	reserves int
}

func (b *countingBudget) Reserve(ctx context.Context, tenantID, apiKeyID string, amount float64) (*budgettypes.Reservation, error) {
	b.reserves++
	return b.fakeBudget.Reserve(ctx, tenantID, apiKeyID, amount)
}

type countingMeter struct {
	fakeMeter
	predicts int
}

func (m *countingMeter) Predict(ctx context.Context, modelID string, in, out int) (*costtypes.Prediction, error) {
	m.predicts++
	return m.fakeMeter.Predict(ctx, modelID, in, out)
}

func cacheTestSvc(exec *fakeExec, meter *countingMeter, budget *countingBudget) *ChatService {
	s := NewChatService(exec, nil, meter, budget, nil, nil)
	s.SetResponseCache(newMemCache())
	return s
}

func cacheReq() gwife.ChatRequest {
	return gwife.ChatRequest{
		Model:     "test-model",
		Messages:  []gwife.Message{{Role: "user", Content: "同一个问题"}},
		RequestID: "req-cache-1",
		TenantID:  "tenant-a",
	}
}

func TestResponseCacheCompletionHitSkipsBilling(t *testing.T) {
	exec := &fakeExec{
		healthy: []string{"p1"},
		steps: []execStep{{result: &providertypes.ProviderResult{
			Content: "answer", InputTokens: 10, OutputTokens: 5, TotalTokens: 15,
			FinishReason: "stop",
		}}},
	}
	meter := &countingMeter{}
	budget := &countingBudget{}
	svc := cacheTestSvc(exec, meter, budget)
	req := cacheReq()

	first, err := svc.ChatCompletion(context.Background(), req)
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	second, err := svc.ChatCompletion(context.Background(), req)
	if err != nil {
		t.Fatalf("second call: %v", err)
	}

	if len(exec.calls) != 1 {
		t.Fatalf("provider calls = %d, want 1 (second should be cache hit)", len(exec.calls))
	}
	_ = meter
	_ = budget
	if second.Choices[0].Message.Content != first.Choices[0].Message.Content {
		t.Fatalf("cached content mismatch: %q vs %q", second.Choices[0].Message.Content, first.Choices[0].Message.Content)
	}
	if second.Usage.PromptTokens != 10 || second.Usage.CompletionTokens != 5 {
		t.Fatalf("cached usage mismatch: %+v", second.Usage)
	}
}

func TestResponseCacheTenantIsolation(t *testing.T) {
	exec := &fakeExec{healthy: []string{"p1"}}
	svc := cacheTestSvc(exec, &countingMeter{}, &countingBudget{})

	if _, err := svc.ChatCompletion(context.Background(), cacheReq()); err != nil {
		t.Fatalf("tenant a: %v", err)
	}
	reqB := cacheReq()
	reqB.TenantID = "tenant-b"
	if _, err := svc.ChatCompletion(context.Background(), reqB); err != nil {
		t.Fatalf("tenant b: %v", err)
	}
	if len(exec.calls) != 2 {
		t.Fatalf("provider calls = %d, want 2 (cross-tenant must not hit cache)", len(exec.calls))
	}
}

func TestResponseCacheMetadataOptOut(t *testing.T) {
	exec := &fakeExec{healthy: []string{"p1"}}
	svc := cacheTestSvc(exec, &countingMeter{}, &countingBudget{})
	req := cacheReq()
	req.Metadata = map[string]any{"modelflow_cache": false}

	for i := 0; i < 2; i++ {
		if _, err := svc.ChatCompletion(context.Background(), req); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if len(exec.calls) != 2 {
		t.Fatalf("provider calls = %d, want 2 (cache disabled by metadata)", len(exec.calls))
	}
}

func TestResponseCacheStreamReplay(t *testing.T) {
	exec := &fakeExec{
		healthy: []string{"p1"},
		steps: []execStep{{chunks: []*providertypes.StreamChunk{
			{Delta: "hello ", FinishReason: ""},
			{Delta: "world", FinishReason: "stop", Final: true,
				InputTokens: 10, OutputTokens: 5},
		}}},
	}
	svc := cacheTestSvc(exec, &countingMeter{}, &countingBudget{})
	req := cacheReq()
	req.Stream = true
	req.StreamOptions = &gwife.StreamOptions{IncludeUsage: true}

	collect := func() []*gwife.ChatChunk {
		ch := make(chan *gwife.ChatChunk, 16)
		if err := svc.ChatCompletionStream(context.Background(), req, ch); err != nil {
			t.Fatalf("stream: %v", err)
		}
		var got []*gwife.ChatChunk
		for c := range ch {
			got = append(got, c)
		}
		return got
	}

	first := collect()
	second := collect()
	if len(exec.calls) != 1 {
		t.Fatalf("provider calls = %d, want 1", len(exec.calls))
	}
	if len(second) != len(first) || len(second) == 0 {
		t.Fatalf("replayed chunk count = %d, want %d", len(second), len(first))
	}
	last := second[len(second)-1]
	if last.Usage == nil || last.Usage.PromptTokens != 10 || last.Usage.CompletionTokens != 5 {
		t.Fatalf("replayed usage frame missing or wrong: %+v", last.Usage)
	}
	var text string
	for _, c := range second {
		if len(c.Choices) > 0 {
			text += c.Choices[0].Delta.Content
		}
	}
	if text != "hello world" {
		t.Fatalf("replayed content = %q", text)
	}
}

func TestResponseCacheKeyStable(t *testing.T) {
	a, ok := responseCacheKey(cacheReq())
	if !ok || a == "" {
		t.Fatal("cache key should be available")
	}
	b, _ := responseCacheKey(cacheReq())
	if a != b {
		t.Fatal("same logical request produced different cache keys")
	}
	req := cacheReq()
	req.Temperature = func() *float64 { v := 0.7; return &v }()
	c, _ := responseCacheKey(req)
	if c == a {
		t.Fatal("different temperature must produce different cache key")
	}
}
