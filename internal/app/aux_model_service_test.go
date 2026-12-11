package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	ctxengine "github.com/modelflow/modelflow/internal/prompt/context"
	promptiface "github.com/modelflow/modelflow/internal/prompt/ifaces"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
)

// fakeAuxProvider 是 auxProviderManager 的测试替身。
type fakeAuxProvider struct {
	healthy []string
	result  *providertypes.ProviderResult
	err     error

	gotProviderID string
	gotRequest    providertypes.ProviderRequest
}

func (f *fakeAuxProvider) Execute(_ context.Context, providerID string, req providertypes.ProviderRequest) (*providertypes.ProviderResult, error) {
	f.gotProviderID = providerID
	f.gotRequest = req
	return f.result, f.err
}

func (f *fakeAuxProvider) ListHealthy(context.Context) ([]string, error) {
	return f.healthy, nil
}

func TestExecuteOptimizationUsesHintAndProviderUsage(t *testing.T) {
	fake := &fakeAuxProvider{
		healthy: []string{"provider-1"},
		result: &providertypes.ProviderResult{
			Content:        "优化后的提示词",
			InputTokens:    120,
			OutputTokens:   30,
			TotalTokens:    150,
			TokenPrecision: "PRECISE_PROVIDER",
			LatencyMs:      12,
		},
	}
	svc := NewAuxModelService(nil, fake, nil)

	res, err := svc.ExecuteOptimization(context.Background(), promptiface.OptimizationParams{
		RequestID:    "opt-test",
		TenantID:     defaultTenantID,
		SystemPrompt: "system",
		UserPrompt:   "user",
		ModelHint:    "mock-chat",
		MaxTokens:    256,
	})
	if err != nil {
		t.Fatalf("ExecuteOptimization error: %v", err)
	}
	if fake.gotProviderID != "provider-1" {
		t.Fatalf("provider = %q, want provider-1", fake.gotProviderID)
	}
	if fake.gotRequest.Model != "mock-chat" {
		t.Fatalf("model = %q, want mock-chat", fake.gotRequest.Model)
	}
	if fake.gotRequest.Temperature == nil || *fake.gotRequest.Temperature != auxDefaultTemperature {
		t.Fatalf("temperature = %v, want %v", fake.gotRequest.Temperature, auxDefaultTemperature)
	}
	if fake.gotRequest.MaxTokens == nil || *fake.gotRequest.MaxTokens != 256 {
		t.Fatalf("max tokens = %v, want 256", fake.gotRequest.MaxTokens)
	}
	if res.TotalTokens != 150 || res.InputTokens != 120 || res.OutputTokens != 30 {
		t.Fatalf("tokens = %d/%d/%d, want 120/30/150", res.InputTokens, res.OutputTokens, res.TotalTokens)
	}
	if res.Content != "优化后的提示词" {
		t.Fatalf("content = %q", res.Content)
	}
}

func TestSummarizeParsesWrappedJSON(t *testing.T) {
	fake := &fakeAuxProvider{
		healthy: []string{"provider-1"},
		result: &providertypes.ProviderResult{
			Content:      "```json\n{\"summary\":\"讨论了服务拆分与回滚\"}\n```",
			InputTokens:  80,
			OutputTokens: 20,
			TotalTokens:  100,
		},
	}
	svc := NewAuxModelService(nil, fake, nil)

	res, err := svc.Summarize(context.Background(), ctxengine.SummarizeRequest{
		RequestID:    "ctx-test",
		TenantID:     defaultTenantID,
		ModelHint:    "mock-chat",
		TargetTokens: 128,
		Messages: []ctxengine.MessageEntry{
			{Sequence: 1, Role: "user", Content: "旧消息", Tokens: 10},
		},
	})
	if err != nil {
		t.Fatalf("Summarize error: %v", err)
	}
	if res.Summary != "讨论了服务拆分与回滚" {
		t.Fatalf("summary = %q", res.Summary)
	}
	if res.InputTokens != 80 || res.OutputTokens != 20 {
		t.Fatalf("tokens = %d/%d, want 80/20", res.InputTokens, res.OutputTokens)
	}
	if fake.gotRequest.MaxTokens == nil || *fake.gotRequest.MaxTokens != 128 {
		t.Fatalf("summary max tokens = %v, want 128", fake.gotRequest.MaxTokens)
	}
}

func TestAuxCallEstimatesTokensWhenProviderOmitsUsage(t *testing.T) {
	fake := &fakeAuxProvider{
		healthy: []string{"provider-1"},
		result: &providertypes.ProviderResult{
			Content: "摘要正文",
		},
	}
	svc := NewAuxModelService(nil, fake, nil)

	res, err := svc.Summarize(context.Background(), ctxengine.SummarizeRequest{
		RequestID: "ctx-estimate",
		ModelHint: "mock-chat",
		Messages: []ctxengine.MessageEntry{
			{Sequence: 1, Role: "user", Content: strings.Repeat("历史", 20), Tokens: 40},
		},
	})
	if err != nil {
		t.Fatalf("Summarize error: %v", err)
	}
	if res.InputTokens <= 0 || res.OutputTokens <= 0 {
		t.Fatalf("estimated tokens should be positive, got in=%d out=%d", res.InputTokens, res.OutputTokens)
	}
}

func TestAuxCallRequiresResolvableModel(t *testing.T) {
	svc := NewAuxModelService(nil, &fakeAuxProvider{healthy: nil}, nil)

	if _, err := svc.ExecuteOptimization(context.Background(), promptiface.OptimizationParams{}); err == nil {
		t.Fatal("expected error when no model hint and no healthy provider")
	}

	svc = NewAuxModelService(nil, &fakeAuxProvider{healthy: []string{"p1", "p2"}}, nil)
	if _, err := svc.ExecuteOptimization(context.Background(), promptiface.OptimizationParams{ModelHint: "unknown"}); err == nil {
		t.Fatal("expected error when model hint cannot be resolved to a unique provider")
	}
}

func TestAuxCallPropagatesProviderError(t *testing.T) {
	fake := &fakeAuxProvider{
		healthy: []string{"provider-1"},
		err:     errors.New("upstream timeout"),
	}
	svc := NewAuxModelService(nil, fake, nil)

	_, err := svc.ExecuteOptimization(context.Background(), promptiface.OptimizationParams{ModelHint: "mock-chat"})
	if err == nil || !strings.Contains(err.Error(), "upstream timeout") {
		t.Fatalf("error = %v, want wrapped upstream timeout", err)
	}
}
