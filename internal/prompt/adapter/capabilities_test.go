package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	prompttypes "github.com/modelflow/modelflow/internal/prompt/types"
)

type fakeLookup struct {
	info  *CapabilityInfo
	err   error
	calls int
}

func (f *fakeLookup) LookupCapabilities(ctx context.Context, tenantID, providerType, modelID string) (*CapabilityInfo, error) {
	f.calls++
	return f.info, f.err
}

func TestProviderCapabilitiesProfiles(t *testing.T) {
	cases := []struct {
		provider string
		state    string
		want     bool
	}{
		{"openai", "json_schema", true},
		{"deepseek", "reasoning", true},
		{"ollama", "developer_role", false},
		{"anthropic", "prompt_caching", true},
		{"claude", "system_role", true},
		{"gemini", "video_input", true},
		{"moonshot", "tool_calling", true},
		{"zhipu", "streaming", true},
		{"openai_compatible", "tool_calling", false},
		{"unknown", "chat_completion", false},
	}
	for _, tc := range cases {
		caps, ok := ProviderCapabilities(tc.provider)
		if tc.provider == "openai_compatible" || tc.provider == "unknown" {
			if ok {
				t.Fatalf("%s 不应提供默认能力假设", tc.provider)
			}
			continue
		}
		if !ok {
			t.Fatalf("%s 应识别 Provider 能力档", tc.provider)
		}
		if caps.Available(tc.state) != tc.want {
			t.Fatalf("%s.%s = %v, want %v", tc.provider, tc.state, caps.Available(tc.state), tc.want)
		}
		if caps.Metadata.Source == "" || caps.Metadata.Verified || caps.Metadata.Confidence != "medium" {
			t.Fatalf("%s 元数据应标注为中等可信的 Provider 默认配置：%+v", tc.provider, caps.Metadata)
		}
	}
}

func TestCapabilitiesFromRegistryTags(t *testing.T) {
	caps := CapabilitiesFromInfo(CapabilityInfo{
		ProviderType:    "openai_compatible",
		ModelID:         "custom-v1",
		TenantID:        "tenant-a",
		Tags:            []string{"chat", "system", "tool_call", "json_output", "vision", "code", "vision"},
		ContextWindow:   32000,
		MaxOutputTokens: 4000,
	})
	for _, name := range []string{"chat_completion", "system_role", "tool_calling", "json_mode", "image_input"} {
		if !caps.Available(name) {
			t.Fatalf("tag 应开启能力 %s：%+v", name, caps.States)
		}
	}
	if caps.Available("json_schema") || caps.Available("parallel_tool_calling") {
		t.Fatal("注册表未声明的能力不得由 Provider 默认配置补齐")
	}
	if caps.MaxContextTokens != 32000 || caps.MaxOutputTokens != 4000 {
		t.Fatalf("窗口字段丢失：%+v", caps)
	}
	if len(caps.SupportedContentTypes) != 1 || caps.SupportedContentTypes[0] != "image" {
		t.Fatalf("内容类型应去重：%v", caps.SupportedContentTypes)
	}
	if len(caps.SupportedParameters) != 1 || caps.SupportedParameters[0] != "code" {
		t.Fatalf("未知标签应记录为参数而非猜测能力：%v", caps.SupportedParameters)
	}
	if caps.State("developer_role") != CapabilityUnknown {
		t.Fatal("未声明能力必须是 unknown 而不是 unsupported")
	}
	if caps.Metadata.Source != "model_registry" || caps.Metadata.Confidence != "high" {
		t.Fatalf("注册表来源元数据错误：%+v", caps.Metadata)
	}
}

func TestCapabilitiesStateAndIsZero(t *testing.T) {
	if !DefaultCapabilities().IsZero() {
		t.Fatal("默认能力集应为空")
	}
	caps := OpenAICapabilities()
	if caps.IsZero() {
		t.Fatal("已声明能力集不应为空")
	}
	caps.States["tool_calling"] = CapabilityDegraded
	if caps.Available("tool_calling") {
		t.Fatal("degraded 在严格模式下不可用")
	}
	caps.States["json_mode"] = CapabilityUnsupported
	if caps.State("json_mode") != CapabilityUnsupported {
		t.Fatal("显式 unsupported 应优先于 bool 字段")
	}
	if caps.State("unlisted") != CapabilityUnknown {
		t.Fatal("未知能力应返回 unknown")
	}
}

func TestRegistryResolverPrefersRegistry(t *testing.T) {
	lookup := &fakeLookup{info: &CapabilityInfo{Tags: []string{"chat", "tool_call"}, ContextWindow: 8000}}
	r := NewRegistryResolver(lookup, NewDefaultResolver())
	caps, ok := r.ResolveContext(context.Background(), "tenant-a", "openai", "gpt-x")
	if !ok || !caps.Available("tool_calling") || caps.Available("json_schema") {
		t.Fatalf("注册表结果应优先且不被 Provider 默认补齐：%+v ok=%v", caps, ok)
	}
	if lookup.calls != 1 {
		t.Fatalf("应查询注册表一次，实际 %d 次", lookup.calls)
	}

	lookup = &fakeLookup{err: errors.New("db down")}
	r = NewRegistryResolver(lookup, NewDefaultResolver())
	caps, ok = r.ResolveContext(context.Background(), "tenant-a", "openai", "gpt-x")
	if !ok || !caps.Available("json_schema") {
		t.Fatalf("查询失败应回退 Provider 默认配置：%+v ok=%v", caps, ok)
	}

	lookup = &fakeLookup{}
	r = NewRegistryResolver(lookup, NewDefaultResolver())
	caps, ok = r.ResolveContext(context.Background(), "tenant-a", "unknown", "x")
	if ok || !caps.IsZero() {
		t.Fatalf("无注册表数据且未知 Provider 应严格拒绝：%+v ok=%v", caps, ok)
	}
}

func TestTransformerUsesResolverWhenTargetMissing(t *testing.T) {
	lookup := &fakeLookup{info: &CapabilityInfo{Tags: []string{"chat", "system"}, ContextWindow: 100000}}
	tr := NewTransformer(Capabilities{}, DefaultAdaptationOptions(), NewRegistryResolver(lookup, nil))
	req := &prompttypes.PromptRequest{
		ProviderType: "openai_compatible",
		ModelID:      "custom-v1",
		Messages:     []prompttypes.Message{{Role: prompttypes.RoleSystem, Content: "hello"}},
		Tools:        []json.RawMessage{json.RawMessage(`{"type":"function"}`)},
	}
	res := tr.Transform(req, Capabilities{})
	if res.Status != StatusRejected || !strings.Contains(res.RejectReason, "Tool Calling") {
		t.Fatalf("应基于注册表能力拒绝未声明的 tool calling：%+v", res)
	}
	if lookup.calls != 1 {
		t.Fatalf("应调用解析器一次，实际 %d", lookup.calls)
	}
}

func TestTransformerRejectsContextWindowOverflow(t *testing.T) {
	caps := Capabilities{ChatCompletion: true, SystemRole: true, MaxContextTokens: 20, MaxOutputTokens: 10}
	tr := NewTransformer(caps, DefaultAdaptationOptions(), nil)
	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{{Role: prompttypes.RoleUser, Content: strings.Repeat("word ", 40)}},
	}
	res := tr.Transform(req, Capabilities{})
	if res.Status != StatusRejected || !strings.Contains(res.RejectReason, "窗口") {
		t.Fatalf("超窗请求应被拒绝：%+v", res)
	}
}
