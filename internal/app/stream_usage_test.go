package app

import (
	"context"
	"testing"
	"time"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
)

// include_usage=true 时，AUTO 流式在内容帧之后输出一个 choices 为空、
// usage 与账本口径一致的独立帧。
func TestChatAutoStreamIncludeUsage(t *testing.T) {
	exec := &fakeExec{steps: []execStep{{
		chunks: []*providertypes.StreamChunk{
			{Delta: "hello", InputTokens: 12, OutputTokens: 7, Final: true},
		},
	}}}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	req := autoReq()
	req.StreamOptions = &gwife.StreamOptions{IncludeUsage: true}
	ch := make(chan *gwife.ChatChunk, 16)
	if err := s.chatAutoStream(context.Background(), req, testRec(), time.Now(), ch); err != nil {
		t.Fatalf("stream: %v", err)
	}
	close(ch)

	var usageFrames []*gwife.ChatChunk
	for c := range ch {
		if c.Usage != nil {
			usageFrames = append(usageFrames, c)
		}
	}
	if len(usageFrames) != 1 {
		t.Fatalf("usage frames = %d, want 1", len(usageFrames))
	}
	got := usageFrames[0]
	if len(got.Choices) != 0 {
		t.Errorf("usage frame choices = %v, want empty", got.Choices)
	}
	if got.Usage.PromptTokens != 12 || got.Usage.CompletionTokens != 7 || got.Usage.TotalTokens != 19 {
		t.Errorf("usage = %+v, want 12/7/19", got.Usage)
	}
	if got.Model != "gpt-a" {
		t.Errorf("usage frame model = %q, want gpt-a", got.Model)
	}
}

// 未开启 include_usage 时不得输出 usage 帧（保持既有 SSE 行为）。
func TestChatAutoStreamNoUsageByDefault(t *testing.T) {
	exec := &fakeExec{steps: []execStep{{
		chunks: []*providertypes.StreamChunk{
			{Delta: "hello", InputTokens: 12, OutputTokens: 7, Final: true},
		},
	}}}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	ch := make(chan *gwife.ChatChunk, 16)
	if err := s.chatAutoStream(context.Background(), autoReq(), testRec(), time.Now(), ch); err != nil {
		t.Fatalf("stream: %v", err)
	}
	close(ch)

	for c := range ch {
		if c.Usage != nil {
			t.Fatalf("unexpected usage frame without include_usage: %+v", c.Usage)
		}
	}
}

// 上游未提供 token 时，usage 帧回退到估算值，且与账本 effectiveUsage 同口径。
func TestChatAutoStreamUsageFallbackEstimated(t *testing.T) {
	exec := &fakeExec{steps: []execStep{{
		chunks: []*providertypes.StreamChunk{{Delta: "hello world", Final: true}},
	}}}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	req := autoReq()
	req.StreamOptions = &gwife.StreamOptions{IncludeUsage: true}
	ch := make(chan *gwife.ChatChunk, 16)
	if err := s.chatAutoStream(context.Background(), req, testRec(), time.Now(), ch); err != nil {
		t.Fatalf("stream: %v", err)
	}
	close(ch)

	var usage *gwife.Usage
	for c := range ch {
		if c.Usage != nil {
			usage = c.Usage
		}
	}
	if usage == nil {
		t.Fatal("usage frame missing")
	}
	if usage.PromptTokens <= 0 || usage.CompletionTokens <= 0 || usage.TotalTokens != usage.PromptTokens+usage.CompletionTokens {
		t.Errorf("estimated usage = %+v, want positive and summed", usage)
	}
}
