package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	ctxengine "github.com/modelflow/modelflow/internal/prompt/context"
	"github.com/modelflow/modelflow/internal/prompt/types"
)

// fakeCompressionStore 记录落库输入，便于断言。
type fakeCompressionStore struct {
	saved   []types.ContextCommitInput
	detail  *types.ContextCommitDetail
	saveErr error
	getErr  error
}

func (f *fakeCompressionStore) Save(_ context.Context, in types.ContextCommitInput) (*types.ContextCommitRecord, error) {
	if f.saveErr != nil {
		return nil, f.saveErr
	}
	f.saved = append(f.saved, in)
	return &types.ContextCommitRecord{
		ID:        "11111111-1111-1111-1111-111111111111",
		RequestID: in.RequestID,
		Status:    in.Status,
	}, nil
}

func (f *fakeCompressionStore) GetByID(_ context.Context, _ string) (*types.ContextCommitDetail, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.detail, nil
}

func buildContextHistory(turns int) []ctxengine.MessageEntry {
	out := make([]ctxengine.MessageEntry, 0, turns*2)
	for i := 0; i < turns; i++ {
		out = append(out, ctxengine.MessageEntry{
			Sequence: int64(len(out) + 1),
			Role:     "user",
			Content:  fmt.Sprintf("第%d轮用户的请求：请做一个较长的响应，以便 token 估算更充分。", i+1),
			Tokens:   30,
		})
		out = append(out, ctxengine.MessageEntry{
			Sequence: int64(len(out) + 1),
			Role:     "assistant",
			Content:  fmt.Sprintf("第%d轮助手的长响应：好的，我来帮你，这是详细的回复内容。", i+1),
			Tokens:   40,
		})
	}
	return out
}

// compressionScenario 构造一个必然触发压缩的超预算场景。
func compressionScenario() ctxengine.PipelineInput {
	policy := ctxengine.DefaultTriggerPolicy()
	policy.MinHistoryTokens = 100
	policy.MinExpectedSavingTokens = 0
	return ctxengine.PipelineInput{
		RequestID:        "compress-commit-1",
		TenantID:         "00000000-0000-0000-0000-000000000001",
		ModelID:          "gpt-4o-mini",
		ContextWindow:    800,
		MaxOutputTokens:  200,
		SystemPrompt:     "你是助手。",
		CurrentUserInput: "请帮我做一件事，这件事与历史有关。",
		History:          buildContextHistory(8),
		PolicyOverride:   &policy,
	}
}

// TestContextService_PersistSucceededCompression 成功压缩应落库并回填 CompressionID。
func TestContextService_PersistSucceededCompression(t *testing.T) {
	store := &fakeCompressionStore{}
	svc := NewContextService(ctxengine.NewPipeline(nil), store)

	in := compressionScenario()
	res, err := svc.Compress(context.Background(), in)
	if err != nil {
		t.Fatalf("Compress 失败: %v", err)
	}
	if res.Status != ctxengine.StatusSucceeded {
		t.Fatalf("期望 succeeded，实际 %q warnings=%v", res.Status, res.Warnings)
	}
	if len(store.saved) != 1 {
		t.Fatalf("应落库 1 条记录，实际 %d", len(store.saved))
	}

	saved := store.saved[0]
	if saved.RequestID != in.RequestID {
		t.Fatalf("RequestID 不一致，期望 %q 实际 %q", in.RequestID, saved.RequestID)
	}
	if saved.Status != string(ctxengine.StatusSucceeded) {
		t.Fatalf("落库状态应为 succeeded，实际 %q", saved.Status)
	}
	if saved.OriginalSnapshot == "" || saved.CompressedSnapshot == "" {
		t.Fatalf("应写入原始与压缩快照")
	}
	if saved.SavedTokens != res.SavedTokens || saved.OriginalTokens != res.OriginalTokens {
		t.Fatalf("Token 计量与结果不一致")
	}
	if len(saved.Budget) == 0 || len(saved.Policy) == 0 {
		t.Fatalf("应写入 budget/policy JSON")
	}
	if res.CompressionID == "" {
		t.Fatalf("应回填 CompressionID")
	}
}

// TestContextService_SkippedNotPersisted 预算充足跳过时不落库。
func TestContextService_SkippedNotPersisted(t *testing.T) {
	store := &fakeCompressionStore{}
	svc := NewContextService(ctxengine.NewPipeline(nil), store)

	in := ctxengine.PipelineInput{
		RequestID:       "skip-commit-1",
		ContextWindow:   100000,
		MaxOutputTokens: 1000,
		SystemPrompt:    "你是助手。",
		History:         buildContextHistory(2),
	}
	res, err := svc.Compress(context.Background(), in)
	if err != nil {
		t.Fatalf("Compress 失败: %v", err)
	}
	if res.Status != ctxengine.StatusSkipped {
		t.Fatalf("期望 skipped，实际 %q", res.Status)
	}
	if len(store.saved) != 0 {
		t.Fatalf("skipped 不应落库，实际 %d 条", len(store.saved))
	}
	if res.CompressionID != "" {
		t.Fatalf("skipped 不应回填 CompressionID")
	}
}

// TestContextService_PersistFailureKeepsResult 落库失败只追加告警，不影响压缩结果。
func TestContextService_PersistFailureKeepsResult(t *testing.T) {
	store := &fakeCompressionStore{saveErr: errors.New("db down")}
	svc := NewContextService(ctxengine.NewPipeline(nil), store)

	res, err := svc.Compress(context.Background(), compressionScenario())
	if err != nil {
		t.Fatalf("落库失败不应返回错误: %v", err)
	}
	if res.Status != ctxengine.StatusSucceeded {
		t.Fatalf("压缩结果应保留 succeeded，实际 %q", res.Status)
	}
	joined := strings.Join(res.Warnings, "；")
	if !strings.Contains(joined, "压缩记录持久化失败") {
		t.Fatalf("应提示持久化失败，实际 warnings=%v", res.Warnings)
	}
	if res.CompressionID != "" {
		t.Fatalf("落库失败不应回填 CompressionID")
	}
}

// TestContextService_DefaultRequestID 未传 request_id 时自动生成。
func TestContextService_DefaultRequestID(t *testing.T) {
	store := &fakeCompressionStore{}
	svc := NewContextService(ctxengine.NewPipeline(nil), store)

	in := compressionScenario()
	in.RequestID = ""
	res, err := svc.Compress(context.Background(), in)
	if err != nil {
		t.Fatalf("Compress 失败: %v", err)
	}
	if !strings.HasPrefix(res.RequestID, "ctx-") {
		t.Fatalf("应生成 ctx- 前缀的 request_id，实际 %q", res.RequestID)
	}
	if len(store.saved) != 1 || store.saved[0].RequestID != res.RequestID {
		t.Fatalf("落库 request_id 应与结果一致")
	}
}

// TestContextService_Get 查询透传到 store。
func TestContextService_Get(t *testing.T) {
	want := &types.ContextCommitDetail{Run: &types.ContextCommitRecord{ID: "abc"}}
	store := &fakeCompressionStore{detail: want}
	svc := NewContextService(ctxengine.NewPipeline(nil), store)

	got, err := svc.Get(context.Background(), "abc")
	if err != nil {
		t.Fatalf("Get 失败: %v", err)
	}
	if got != want {
		t.Fatalf("应返回 store 结果")
	}
}
