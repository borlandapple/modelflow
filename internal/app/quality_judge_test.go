package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	qiface "github.com/modelflow/modelflow/internal/quality/interface"
)

func TestQualityJudgeUsesUnifiedProviderChain(t *testing.T) {
	fake := &fakeAuxProvider{
		healthy: []string{"provider-1"},
		result: &providertypes.ProviderResult{
			Content:        `{"score":80,"result":"pass","reason":"ok","evidence":"见输出"}`,
			InputTokens:    900,
			OutputTokens:   100,
			TotalTokens:    1000,
			TokenPrecision: "PRECISE_PROVIDER",
			LatencyMs:      33,
		},
	}
	meter := &fakeMeter{cost: 0.02}
	svc := NewAuxModelService(nil, fake, meter)
	judge := NewQualityJudge(svc, "judge-model")

	out, err := judge.Evaluate(context.Background(), qiface.JudgeInput{
		RequestID: "judge-req", TenantID: defaultTenantID,
		ModelHint: "ignored-hint", SystemPrompt: "sys", UserPrompt: "usr",
	})
	if err != nil {
		t.Fatal(err)
	}
	// 配置的 Judge 模型优先于请求侧 hint，保证成本口径可控。
	if fake.gotProviderID != "provider-1" || fake.gotRequest.Model != "judge-model" {
		t.Errorf("route = %s / %s", fake.gotProviderID, fake.gotRequest.Model)
	}
	if fake.gotRequest.Temperature == nil || *fake.gotRequest.Temperature != auxDefaultTemperature {
		t.Errorf("temperature = %v", fake.gotRequest.Temperature)
	}
	if fake.gotRequest.MaxTokens == nil || *fake.gotRequest.MaxTokens != judgeMaxTokens {
		t.Errorf("max_tokens = %v", fake.gotRequest.MaxTokens)
	}
	if !strings.Contains(fake.gotRequest.Messages[0].Content, "sys") ||
		!strings.Contains(fake.gotRequest.Messages[1].Content, "usr") {
		t.Errorf("prompts not forwarded: %+v", fake.gotRequest.Messages)
	}
	// 无 DB 时 auxRoute.modelID 为空，predictCost 返回 0；计价与账本写入由注册表中的 Judge 模型承担。
	if out.Content != fake.result.Content || out.TotalTokens != 1000 || out.Model != "judge-model" ||
		out.Cost != 0 || out.LatencyMs != 33 {
		t.Errorf("output mapping = %+v", out)
	}
}

func TestQualityJudgePropagatesProviderError(t *testing.T) {
	fake := &fakeAuxProvider{healthy: []string{"provider-1"}, err: errors.New("upstream down")}
	judge := NewQualityJudge(NewAuxModelService(nil, fake, nil), "")
	_, err := judge.Evaluate(context.Background(), qiface.JudgeInput{
		RequestID: "judge-req", TenantID: defaultTenantID, ModelHint: "mock-chat",
	})
	if err == nil || !strings.Contains(err.Error(), "upstream down") {
		t.Fatalf("expected provider error, got %v", err)
	}
}
