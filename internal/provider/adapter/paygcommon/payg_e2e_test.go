package paygcommon_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/geminipayg"
	"github.com/modelflow/modelflow/internal/provider/adapter/openrouterpayg"
	"github.com/modelflow/modelflow/internal/provider/adapter/siliconflowpayg"
	"github.com/modelflow/modelflow/internal/provider/adapter/volcpayg"
	"github.com/modelflow/modelflow/internal/provider/adapter/xaipayg"
	"github.com/modelflow/modelflow/internal/provider/adapter/xiaomimimopayg"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// namedProvider 是各 payg 适配器实际满足的接口：iface.Provider 加上 BaseURL()。
type namedProvider interface {
	iface.Provider
	BaseURL() string
}

// paygCase 描述一个按量 Provider 的真实适配器与它的官方默认端点/探测模型。
type paygCase struct {
	ptype       types.ProviderType
	wantBaseURL string
	probeModel  string
	catalogSize int
	newAdapter  func(baseURL string, timeout time.Duration) namedProvider
}

func paygCases() []paygCase {
	return []paygCase{
		{types.ProviderTypeVolcPayg, types.VolcPaygBaseURL, "doubao-seed-2-1-pro-260915", len(types.VolcPaygModels()), func(b string, t time.Duration) namedProvider { return volcpayg.New(b, t) }},
		{types.ProviderTypeSiliconflowPayg, types.SiliconflowPaygBaseURL, "Qwen/Qwen3-8B", len(types.SiliconflowPaygModels()), func(b string, t time.Duration) namedProvider { return siliconflowpayg.New(b, t) }},
		{types.ProviderTypeGeminiPayg, types.GeminiPaygBaseURL, "gemini-2.5-flash", len(types.GeminiPaygModels()), func(b string, t time.Duration) namedProvider { return geminipayg.New(b, t) }},
		{types.ProviderTypeXaiPayg, types.XaiPaygBaseURL, "grok-3", len(types.XaiPaygModels()), func(b string, t time.Duration) namedProvider { return xaipayg.New(b, t) }},
		{types.ProviderTypeOpenrouterPayg, types.OpenrouterPaygBaseURL, "deepseek/deepseek-chat", len(types.OpenrouterPaygModels()), func(b string, t time.Duration) namedProvider { return openrouterpayg.New(b, t) }},
		{types.ProviderTypeXiaomiMimoPayg, types.XiaomiMimoPaygBaseURL, "mimo-v2-flash", len(types.XiaomiMimoPaygModels()), func(b string, t time.Duration) namedProvider { return xiaomimimopayg.New(b, t) }},
	}
}

// mockUpstream 模拟一个标准 OpenAI 兼容端点：/chat/completions 同时支持
// 非流式 JSON 与流式 SSE（含 usage 帧），/models 返回模型列表。
// 同时记录每个请求是否带了正确的 Bearer 鉴权头。
type mockUpstream struct {
	server     *httptest.Server
	mu         sync.Mutex
	authSeen   map[string]int // observed Authorization header -> count
	modelCalls int
}

func newMockUpstream() *mockUpstream {
	m := &mockUpstream{authSeen: map[string]int{}}
	mux := http.NewServeMux()

	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.authSeen[r.Header.Get("Authorization")]++
		m.mu.Unlock()

		var req struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		reply := "mock-reply:" + req.Model

		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			chunks := []map[string]any{
				{"id": "cmpl-e2e", "object": "chat.completion.chunk", "model": req.Model,
					"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant", "content": "hello "}, "finish_reason": nil}}},
				{"id": "cmpl-e2e", "object": "chat.completion.chunk", "model": req.Model,
					"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": reply}, "finish_reason": nil}}},
				{"id": "cmpl-e2e", "object": "chat.completion.chunk", "model": req.Model,
					"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
					"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 6, "total_tokens": 16,
						"prompt_tokens_details": map[string]any{"cached_tokens": 4}}},
			}
			for _, c := range chunks {
				b, _ := json.Marshal(c)
				fmt.Fprintf(w, "data: %s\n\n", b)
				if flusher != nil {
					flusher.Flush()
				}
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
			if flusher != nil {
				flusher.Flush()
			}
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "cmpl-e2e", "object": "chat.completion", "model": req.Model,
			"choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": reply}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 6, "total_tokens": 16,
				"prompt_tokens_details": map[string]any{"cached_tokens": 4}},
		})
	})

	mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.authSeen[r.Header.Get("Authorization")]++
		m.modelCalls++
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": "list",
			"data": []any{
				map[string]any{"id": "live-model-a", "object": "model"},
				map[string]any{"id": "live-model-b", "object": "model"},
			},
		})
	})

	m.server = httptest.NewServer(mux)
	return m
}

func (m *mockUpstream) close() { m.server.Close() }

func (m *mockUpstream) snapshot() (map[string]int, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]int, len(m.authSeen))
	for k, v := range m.authSeen {
		out[k] = v
	}
	return out, m.modelCalls
}

// TestSixPaygProvidersE2E 用本地 mock 端点跑通 6 个新 Provider 的真实出站适配器：
// 非流式 chat、流式 chat（含 usage）、健康探测、模型同步、鉴权头注入。
func TestSixPaygProvidersE2E(t *testing.T) {
	// 触发所有 adapter 的 init() 注册（import 副作用），核对工厂注册。
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}

	up := newMockUpstream()
	defer up.close()

	creds := iface.Credentials{APIKey: "sk-e2e-test-key"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for _, tc := range paygCases() {
		t.Run(string(tc.ptype), func(t *testing.T) {
			if !registered[tc.ptype] {
				t.Fatalf("provider type %s 未在工厂注册", tc.ptype)
			}
			if got := types.DefaultBaseURL(tc.ptype); got != tc.wantBaseURL {
				t.Fatalf("默认端点 = %q, 期望 %q", got, tc.wantBaseURL)
			}

			// ① 默认端点适配（baseURL 留空自动带出官方端点）
			def := tc.newAdapter("", 3*time.Second)
			if def.Name() != string(tc.ptype) || def.BaseURL() != tc.wantBaseURL {
				t.Fatalf("默认构造 name=%q baseURL=%q", def.Name(), def.BaseURL())
			}

			// ② 指向 mock 的真实适配器
			p := tc.newAdapter(up.server.URL, 5*time.Second)

			// ③ 非流式 Execute
			res, err := p.Execute(ctx, types.ProviderRequest{
				Model:    tc.probeModel,
				Messages: []types.Message{{Role: "user", Content: "hi"}},
			}, creds)
			if err != nil {
				t.Fatalf("Execute 失败: %v", err)
			}
			wantContent := "mock-reply:" + tc.probeModel
			if res.Content != wantContent {
				t.Errorf("content = %q, 期望 %q", res.Content, wantContent)
			}
			if res.InputTokens != 10 || res.OutputTokens != 6 || res.TotalTokens != 16 || res.CachedTokens != 4 {
				t.Errorf("usage 解析错误: %+v", res)
			}
			if res.TokenPrecision != "PRECISE_PROVIDER" {
				t.Errorf("token_precision = %q", res.TokenPrecision)
			}

			// ④ 流式 ExecuteStream（含 usage 帧）
			ch := make(chan *types.StreamChunk, 32)
			if err := p.ExecuteStream(ctx, types.ProviderRequest{
				Model:    tc.probeModel,
				Messages: []types.Message{{Role: "user", Content: "hi"}},
				Stream:   true,
			}, creds, ch); err != nil {
				t.Fatalf("ExecuteStream 失败: %v", err)
			}
			var b strings.Builder
			var finalIn, finalOut, finalCached int
			gotFinal := false
			for c := range ch {
				b.WriteString(c.Delta)
				if c.Final {
					gotFinal = true
					finalIn, finalOut, finalCached = c.InputTokens, c.OutputTokens, c.CachedTokens
				}
			}
			if b.String() != "hello "+wantContent {
				t.Errorf("流式拼接 = %q, 期望 %q", b.String(), "hello "+wantContent)
			}
			if !gotFinal || finalIn != 10 || finalOut != 6 || finalCached != 4 {
				t.Errorf("流式 usage 帧错误: final=%v in=%d out=%d cached=%d", gotFinal, finalIn, finalOut, finalCached)
			}

			// ⑤ 健康探测
			h, err := p.HealthCheck(ctx, creds)
			if err != nil {
				t.Fatalf("HealthCheck 失败: %v", err)
			}
			if h.Status != types.HealthHealthy {
				t.Errorf("health = %q, 期望 healthy (err=%s)", h.Status, h.Error)
			}

			// ⑥ 模型同步（静态目录回退：应返回内置目录，不发 /models 请求）
			models, err := p.ListModels(ctx, creds)
			if err != nil {
				t.Fatalf("ListModels 失败: %v", err)
			}
			if len(models) != tc.catalogSize || tc.catalogSize == 0 {
				t.Errorf("model 数量 = %d, 期望内置目录 %d", len(models), tc.catalogSize)
			}
			// 探测模型必须存在于内置目录中，否则健康探测会选到不存在的模型。
			found := false
			for _, m := range models {
				if m.ID == tc.probeModel {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("探测模型 %q 不在内置目录中", tc.probeModel)
			}

			t.Logf("✓ %s 跑通：Execute / Stream(usage) / Health / Models 全绿，默认端点 %s", tc.ptype, tc.wantBaseURL)
		})
	}

	// 鉴权头：每个案例 Execute+Stream+HealthCheck 各带一次 Bearer，共 6*3=18 次；
	// 模型同步走静态目录不应发请求，但探测模型都在内置目录里，所以 modelCalls 应为 0。
	authSeen, modelCalls := up.snapshot()
	if got := authSeen["Bearer "+creds.APIKey]; got != len(paygCases())*3 {
		t.Errorf("正确鉴权头次数 = %d, 期望 %d；全部观测 = %v", got, len(paygCases())*3, authSeen)
	}
	if modelCalls != 0 {
		t.Errorf("静态目录模式不应调用 /models，实际 %d 次", modelCalls)
	}
	t.Logf("✓ 鉴权头注入 %d 次全部正确；静态目录回退生效（/models 调用 %d 次）", len(paygCases())*3, modelCalls)
}
